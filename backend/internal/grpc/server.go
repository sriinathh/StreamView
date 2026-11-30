package grpc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strings"
	"time"

	pb "github.com/sriinathh/streamview/api/proto/v1"
	"github.com/sriinathh/streamview/internal/models"
	"github.com/sriinathh/streamview/internal/repository"
	"github.com/sriinathh/streamview/internal/services"
	"github.com/sriinathh/streamview/internal/tenant"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// Server implements the StreamViewService gRPC server.
type Server struct {
	pb.UnimplementedStreamViewServiceServer
	serviceName   string
	version       string
	startTime     time.Time
	streamService *services.StreamService
	viewService   *services.ViewService
	logger        *slog.Logger
	grpcServer    *grpc.Server
	dbPing        func(ctx context.Context) error
	redisPing     func(ctx context.Context) error
	authenticator Authenticator
}

type Authenticator interface {
	Authenticate(context.Context, string) (tenant.Identity, error)
}

// NewServer initializes a new gRPC Server instance.
func NewServer(
	serviceName, version string,
	streamService *services.StreamService,
	viewService *services.ViewService,
	dbPing, redisPing func(ctx context.Context) error,
	logger *slog.Logger,
) *Server {
	s := &Server{
		serviceName:   serviceName,
		version:       version,
		startTime:     time.Now().UTC(),
		streamService: streamService,
		viewService:   viewService,
		dbPing:        dbPing,
		redisPing:     redisPing,
		logger:        logger,
	}

	opts := []grpc.ServerOption{
		grpc.ChainUnaryInterceptor(s.unaryLoggingInterceptor, s.unaryAuthInterceptor),
		grpc.StreamInterceptor(s.streamAuthInterceptor),
	}
	s.grpcServer = grpc.NewServer(opts...)
	pb.RegisterStreamViewServiceServer(s.grpcServer, s)

	return s
}

func (s *Server) SetAuthenticator(authenticator Authenticator) {
	s.authenticator = authenticator
}

func (s *Server) unaryAuthInterceptor(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	if s.authenticator == nil || info.FullMethod == "/streamview.v1.StreamViewService/HealthCheck" {
		return handler(ctx, req)
	}
	identity, err := s.authenticateMetadata(ctx)
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, "authentication required")
	}
	return handler(tenant.WithIdentity(ctx, identity), req)
}

func (s *Server) streamAuthInterceptor(srv any, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	if s.authenticator == nil {
		return handler(srv, stream)
	}
	identity, err := s.authenticateMetadata(stream.Context())
	if err != nil {
		return status.Error(codes.Unauthenticated, "authentication required")
	}
	return handler(srv, &authenticatedServerStream{
		ServerStream: stream,
		ctx:          tenant.WithIdentity(stream.Context(), identity),
	})
}

func (s *Server) authenticateMetadata(ctx context.Context) (tenant.Identity, error) {
	values, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return tenant.Identity{}, status.Error(codes.Unauthenticated, "missing authorization metadata")
	}
	for _, value := range values.Get("authorization") {
		parts := strings.SplitN(value, " ", 2)
		if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
			return s.authenticator.Authenticate(ctx, strings.TrimSpace(parts[1]))
		}
	}
	return tenant.Identity{}, status.Error(codes.Unauthenticated, "missing bearer token")
}

type authenticatedServerStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (s *authenticatedServerStream) Context() context.Context {
	return s.ctx
}

// Start begins listening and serving on the specified TCP address (e.g. ":50051").
func (s *Server) Start(addr string) error {
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("failed to listen on gRPC address %s: %w", addr, err)
	}

	s.logger.Info("gRPC server listening", "address", addr)
	return s.grpcServer.Serve(lis)
}

// StartWithListener serves gRPC requests on an existing net.Listener (e.g. bufconn for testing).
func (s *Server) StartWithListener(lis net.Listener) error {
	return s.grpcServer.Serve(lis)
}

// GracefulStop gracefully stops the gRPC server.
func (s *Server) GracefulStop() {
	if s.grpcServer != nil {
		s.logger.Info("shutting down gRPC server gracefully")
		s.grpcServer.GracefulStop()
	}
}

func (s *Server) unaryLoggingInterceptor(
	ctx context.Context,
	req any,
	info *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler,
) (any, error) {
	start := time.Now()
	resp, err := handler(ctx, req)
	duration := time.Since(start)

	code := status.Code(err)
	s.logger.Info("gRPC request",
		"method", info.FullMethod,
		"code", code.String(),
		"duration", duration.String(),
	)
	return resp, err
}

// HealthCheck returns health status.
func (s *Server) HealthCheck(ctx context.Context, req *pb.HealthCheckRequest) (*pb.HealthCheckResponse, error) {
	st := "ok"
	if s.dbPing != nil {
		if err := s.dbPing(ctx); err != nil {
			st = "degraded"
		}
	}
	return &pb.HealthCheckResponse{
		Status:  st,
		Service: s.serviceName,
	}, nil
}

// GetStatus returns detailed system metrics.
func (s *Server) GetStatus(ctx context.Context, req *pb.GetStatusRequest) (*pb.GetStatusResponse, error) {
	activeStreams := 0
	if s.streamService != nil {
		if c, err := s.streamService.CountStreams(ctx); err == nil {
			activeStreams = c
		}
	}

	activeViews := 0
	if s.viewService != nil {
		activeViews = s.viewService.CountViews(ctx)
	}

	dbSt := "in_memory"
	if s.dbPing != nil {
		if err := s.dbPing(ctx); err == nil {
			dbSt = "connected"
		} else {
			dbSt = "disconnected"
		}
	}

	redisSt := "disabled"
	if s.redisPing != nil {
		if err := s.redisPing(ctx); err == nil {
			redisSt = "connected"
		} else {
			redisSt = "disconnected"
		}
	}

	return &pb.GetStatusResponse{
		Service:       s.serviceName,
		Version:       s.version,
		Status:        "ok",
		Uptime:        time.Since(s.startTime).Truncate(time.Millisecond).String(),
		ActiveStreams: int32(activeStreams),
		ActiveViews:   int32(activeViews),
		Database:      dbSt,
		Redis:         redisSt,
	}, nil
}

// CreateStream registers a new event stream.
func (s *Server) CreateStream(ctx context.Context, req *pb.CreateStreamRequest) (*pb.StreamResponse, error) {
	fields := make([]models.StreamField, 0, len(req.Fields))
	for _, f := range req.Fields {
		fields = append(fields, models.StreamField{
			Name:     f.Name,
			Type:     f.Type,
			Required: f.Required,
		})
	}

	stream, err := s.streamService.CreateStream(ctx, models.CreateStreamRequest{
		Name:        req.Name,
		Description: req.Description,
		Source:      req.Source,
		Fields:      fields,
	})
	if err != nil {
		if errors.Is(err, repository.ErrStreamAlreadyExists) {
			return nil, status.Errorf(codes.AlreadyExists, "stream '%s' already exists", req.Name)
		}
		return nil, status.Errorf(codes.InvalidArgument, "failed to create stream: %v", err)
	}

	return toProtoStream(stream), nil
}

// GetStream retrieves stream metadata.
func (s *Server) GetStream(ctx context.Context, req *pb.GetStreamRequest) (*pb.StreamResponse, error) {
	stream, err := s.streamService.GetStream(ctx, req.Id)
	if err != nil {
		if errors.Is(err, repository.ErrStreamNotFound) {
			return nil, status.Errorf(codes.NotFound, "stream '%s' not found", req.Id)
		}
		return nil, status.Errorf(codes.Internal, "failed to get stream: %v", err)
	}
	return toProtoStream(stream), nil
}

// ListStreams returns all registered streams.
func (s *Server) ListStreams(ctx context.Context, req *pb.ListStreamsRequest) (*pb.ListStreamsResponse, error) {
	streams, err := s.streamService.ListStreams(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list streams: %v", err)
	}

	protoStreams := make([]*pb.StreamResponse, 0, len(streams))
	for _, stream := range streams {
		protoStreams = append(protoStreams, toProtoStream(stream))
	}
	return &pb.ListStreamsResponse{Streams: protoStreams}, nil
}

// DeleteStream removes a stream.
func (s *Server) DeleteStream(ctx context.Context, req *pb.DeleteStreamRequest) (*pb.DeleteStreamResponse, error) {
	if err := s.streamService.DeleteStream(ctx, req.Id); err != nil {
		if errors.Is(err, repository.ErrStreamNotFound) {
			return nil, status.Errorf(codes.NotFound, "stream '%s' not found", req.Id)
		}
		return nil, status.Errorf(codes.Internal, "failed to delete stream: %v", err)
	}
	return &pb.DeleteStreamResponse{Message: "stream deleted successfully"}, nil
}

// IngestEvent handles single-event unary ingestion.
func (s *Server) IngestEvent(ctx context.Context, req *pb.IngestEventRequest) (*pb.IngestEventResponse, error) {
	var idempotencyKey string
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if vals := md.Get("idempotency-key"); len(vals) > 0 {
			idempotencyKey = vals[0]
		} else if vals := md.Get("x-idempotency-key"); len(vals) > 0 {
			idempotencyKey = vals[0]
		}
	}

	event, err := s.streamService.IngestEventWithKey(ctx, req.StreamId, req.PayloadJson, idempotencyKey)
	if err != nil {
		if errors.Is(err, repository.ErrStreamNotFound) {
			return nil, status.Errorf(codes.NotFound, "stream '%s' not found", req.StreamId)
		}
		return nil, status.Errorf(codes.InvalidArgument, "failed to ingest event: %v", err)
	}

	return &pb.IngestEventResponse{
		EventId:    event.ID,
		StreamId:   event.StreamID,
		IngestedAt: event.IngestedAt.Format(time.RFC3339),
		Status:     "accepted",
	}, nil
}

// StreamEvents handles high-throughput client streaming ingestion.
func (s *Server) StreamEvents(stream pb.StreamViewService_StreamEventsServer) error {
	start := time.Now()
	var accepted int64
	var rejected int64

	ctx := stream.Context()
	for {
		req, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return stream.SendAndClose(&pb.StreamEventsSummary{
				TotalAccepted: accepted,
				TotalRejected: rejected,
				Duration:      time.Since(start).String(),
			})
		}
		if err != nil {
			return status.Errorf(codes.Unknown, "error receiving event stream: %v", err)
		}

		if _, err := s.streamService.IngestEvent(ctx, req.StreamId, req.PayloadJson); err != nil {
			rejected++
		} else {
			accepted++
		}
	}
}

// CreateView creates a new materialized view.
func (s *Server) CreateView(ctx context.Context, req *pb.CreateViewRequest) (*pb.ViewResponse, error) {
	aggs := make([]models.AggregateDefinition, 0, len(req.Aggregates))
	for _, a := range req.Aggregates {
		aggs = append(aggs, models.AggregateDefinition{
			Function: a.Function,
			Field:    a.Field,
			As:       a.As,
		})
	}

	view, err := s.viewService.CreateView(ctx, models.CreateViewRequest{
		Name:        req.Name,
		Description: req.Description,
		StreamID:    req.StreamId,
		GroupBy:     req.GroupBy,
		Aggregates:  aggs,
	})
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "failed to create view: %v", err)
	}

	return toProtoView(view), nil
}

// GetView retrieves view definition.
func (s *Server) GetView(ctx context.Context, req *pb.GetViewRequest) (*pb.ViewResponse, error) {
	view, err := s.viewService.GetView(ctx, req.Id)
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "materialized view '%s' not found", req.Id)
	}
	return toProtoView(view), nil
}

// ListViews returns all materialized views.
func (s *Server) ListViews(ctx context.Context, req *pb.ListViewsRequest) (*pb.ListViewsResponse, error) {
	views, err := s.viewService.ListViews(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to list views: %v", err)
	}

	protoViews := make([]*pb.ViewResponse, 0, len(views))
	for _, v := range views {
		protoViews = append(protoViews, toProtoView(v))
	}
	return &pb.ListViewsResponse{Views: protoViews}, nil
}

// GetViewData fetches computed projection rows.
func (s *Server) GetViewData(ctx context.Context, req *pb.GetViewDataRequest) (*pb.ViewDataResponse, error) {
	data, err := s.viewService.GetViewData(ctx, req.Id)
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "view data not found: %v", err)
	}

	rowsJSON, _ := json.Marshal(data.Rows)
	return &pb.ViewDataResponse{
		ViewId:    data.ViewID,
		ViewName:  data.ViewName,
		UpdatedAt: data.UpdatedAt.Format(time.RFC3339),
		TotalRows: int32(data.TotalRows),
		RowsJson:  rowsJSON,
	}, nil
}

func toProtoStream(s *models.Stream) *pb.StreamResponse {
	fields := make([]*pb.StreamField, 0, len(s.Fields))
	for _, f := range s.Fields {
		fields = append(fields, &pb.StreamField{
			Name:     f.Name,
			Type:     f.Type,
			Required: f.Required,
		})
	}

	return &pb.StreamResponse{
		Id:          s.ID,
		Name:        s.Name,
		Description: s.Description,
		Source:      s.Source,
		Fields:      fields,
		Status:      s.Status,
		CreatedAt:   s.CreatedAt.Format(time.RFC3339),
		UpdatedAt:   s.UpdatedAt.Format(time.RFC3339),
	}
}

func toProtoView(v *models.View) *pb.ViewResponse {
	aggs := make([]*pb.AggregateDefinition, 0, len(v.Aggregates))
	for _, a := range v.Aggregates {
		aggs = append(aggs, &pb.AggregateDefinition{
			Function: a.Function,
			Field:    a.Field,
			As:       a.As,
		})
	}

	return &pb.ViewResponse{
		Id:              v.ID,
		Name:            v.Name,
		Description:     v.Description,
		StreamId:        v.StreamID,
		GroupBy:         v.GroupBy,
		Aggregates:      aggs,
		Status:          v.Status,
		EventsProcessed: v.EventsProcessed,
		CreatedAt:       v.CreatedAt.Format(time.RFC3339),
		UpdatedAt:       v.UpdatedAt.Format(time.RFC3339),
	}
}
