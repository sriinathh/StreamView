package sqlparser

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/sriinathh/streamview/internal/models"
)

var (
	ErrUnexpectedEOF   = errors.New("unexpected end of SQL statement")
	ErrInvalidSyntax   = errors.New("syntax error in SQL query")
	ErrUnsupportedStmt = errors.New("unsupported SQL statement")
)

// Parser parses a token stream into an AST.
type Parser struct {
	tokens []Token
	pos    int
	length int
}

// NewParser creates a new Parser instance.
func NewParser(tokens []Token) *Parser {
	return &Parser{
		tokens: tokens,
		pos:    0,
		length: len(tokens),
	}
}

// ParseSQL parses a raw SQL string into a ParsedQuery AST.
func ParseSQL(sqlStr string) (*ParsedQuery, error) {
	lexer := NewLexer(strings.TrimSpace(sqlStr))
	tokens, err := lexer.Tokenize()
	if err != nil {
		return nil, err
	}

	parser := NewParser(tokens)
	return parser.Parse()
}

// Parse determines the root statement type and parses it.
func (p *Parser) Parse() (*ParsedQuery, error) {
	tok := p.peek()
	switch tok.Type {
	case TokenCreate:
		stmt, err := p.parseCreateMaterializedView()
		if err != nil {
			return nil, err
		}
		return &ParsedQuery{
			Type:       StatementTypeCreateView,
			CreateView: stmt,
		}, nil
	case TokenSelect:
		stmt, err := p.parseSelect()
		if err != nil {
			return nil, err
		}
		return &ParsedQuery{
			Type:   StatementTypeSelect,
			Select: stmt,
		}, nil
	default:
		return nil, fmt.Errorf("%w: statement must begin with CREATE MATERIALIZED VIEW or SELECT, got '%s'", ErrUnsupportedStmt, tok.Literal)
	}
}

func (p *Parser) parseCreateMaterializedView() (*CreateMaterializedViewStmt, error) {
	// CREATE
	if err := p.expect(TokenCreate); err != nil {
		return nil, err
	}

	// MATERIALIZED
	if err := p.expect(TokenMaterialized); err != nil {
		return nil, err
	}

	// VIEW
	if err := p.expect(TokenView); err != nil {
		return nil, err
	}

	// View Name
	nameTok := p.advance()
	if nameTok.Type != TokenIdentifier {
		return nil, fmt.Errorf("%w: expected view name, got '%s'", ErrInvalidSyntax, nameTok.Literal)
	}
	viewName := nameTok.Literal

	// Optional WITH (description = '...')
	description := ""
	if p.peek().Type == TokenWith {
		p.advance()
		if err := p.expect(TokenLParen); err != nil {
			return nil, err
		}
		for p.peek().Type != TokenRParen && p.peek().Type != TokenEOF {
			keyTok := p.advance()
			if strings.EqualFold(keyTok.Literal, "description") {
				if err := p.expect(TokenEquals); err != nil {
					return nil, err
				}
				valTok := p.advance()
				description = valTok.Literal
			}
			if p.peek().Type == TokenComma {
				p.advance()
			}
		}
		if err := p.expect(TokenRParen); err != nil {
			return nil, err
		}
	}

	// AS
	if err := p.expect(TokenAs); err != nil {
		return nil, err
	}

	// SELECT
	if err := p.expect(TokenSelect); err != nil {
		return nil, err
	}

	// Parse Select Items (Columns and Aggregates)
	var aggregates []AggregateExpr
	var groupByField string

	for {
		tok := p.peek()
		if tok.Type == TokenFrom || tok.Type == TokenEOF {
			break
		}

		// Check if it's an aggregate function: COUNT, SUM, AVG, MIN, MAX
		fnName := strings.ToLower(tok.Literal)
		if isAggregateFunc(fnName) {
			p.advance()
			if err := p.expect(TokenLParen); err != nil {
				return nil, err
			}

			targetField := ""
			argTok := p.advance()
			if argTok.Type == TokenAsterisk || argTok.Literal == "1" {
				targetField = ""
			} else if argTok.Type == TokenIdentifier {
				targetField = argTok.Literal
			} else {
				return nil, fmt.Errorf("%w: invalid argument '%s' in function %s()", ErrInvalidSyntax, argTok.Literal, fnName)
			}

			if err := p.expect(TokenRParen); err != nil {
				return nil, err
			}

			// Alias: AS alias OR default alias
			alias := ""
			if p.peek().Type == TokenAs {
				p.advance()
				aliasTok := p.advance()
				alias = aliasTok.Literal
			} else if p.peek().Type == TokenIdentifier {
				aliasTok := p.advance()
				alias = aliasTok.Literal
			} else {
				if targetField != "" {
					alias = fmt.Sprintf("%s_%s", fnName, targetField)
				} else {
					alias = fnName
				}
			}

			aggregates = append(aggregates, AggregateExpr{
				Function: fnName,
				Field:    targetField,
				Alias:    alias,
			})
		} else if tok.Type == TokenIdentifier {
			// Column (potential group by column)
			p.advance()
			groupByField = tok.Literal

			// Optional AS alias for group column (ignored or mapped)
			if p.peek().Type == TokenAs {
				p.advance()
				p.advance()
			}
		} else {
			return nil, fmt.Errorf("%w: unexpected token '%s' in SELECT clause", ErrInvalidSyntax, tok.Literal)
		}

		if p.peek().Type == TokenComma {
			p.advance()
			continue
		}
		break
	}

	// FROM
	if err := p.expect(TokenFrom); err != nil {
		return nil, err
	}

	// Stream Name
	streamTok := p.advance()
	if streamTok.Type != TokenIdentifier {
		return nil, fmt.Errorf("%w: expected stream name after FROM, got '%s'", ErrInvalidSyntax, streamTok.Literal)
	}
	streamName := streamTok.Literal

	// Optional GROUP BY
	if p.peek().Type == TokenGroup {
		p.advance()
		if err := p.expect(TokenBy); err != nil {
			return nil, err
		}
		groupTok := p.advance()
		if groupTok.Type != TokenIdentifier {
			return nil, fmt.Errorf("%w: expected column name after GROUP BY", ErrInvalidSyntax)
		}
		groupByField = groupTok.Literal
	}

	// Optional TUMBLING WINDOW or SLIDING WINDOW clause
	var windowDef *models.WindowDefinition
	if p.peek().Type == TokenTumbling {
		p.advance() // TUMBLING
		if err := p.expect(TokenWindow); err != nil {
			return nil, err
		}
		dur, err := p.parseDuration()
		if err != nil {
			return nil, err
		}
		windowDef = &models.WindowDefinition{
			Type:     models.WindowTypeTumbling,
			Duration: dur,
			Slide:    dur,
		}
	} else if p.peek().Type == TokenSliding {
		p.advance() // SLIDING
		if err := p.expect(TokenWindow); err != nil {
			return nil, err
		}
		dur, err := p.parseDuration()
		if err != nil {
			return nil, err
		}
		if err := p.expect(TokenSlide); err != nil {
			return nil, err
		}
		slide, err := p.parseDuration()
		if err != nil {
			return nil, err
		}
		windowDef = &models.WindowDefinition{
			Type:     models.WindowTypeSliding,
			Duration: dur,
			Slide:    slide,
		}
	}

	if windowDef != nil {
		if err := windowDef.Validate(); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidSyntax, err)
		}
	}

	// Consume optional trailing semicolon
	if p.peek().Type == TokenSemicolon {
		p.advance()
	}

	if len(aggregates) == 0 {
		return nil, fmt.Errorf("%w: at least one aggregate function (COUNT, SUM, AVG, MIN, MAX) is required in CREATE MATERIALIZED VIEW", ErrInvalidSyntax)
	}

	return &CreateMaterializedViewStmt{
		ViewName:    viewName,
		Description: description,
		StreamName:  streamName,
		GroupBy:     groupByField,
		Aggregates:  aggregates,
		Window:      windowDef,
	}, nil
}

func (p *Parser) parseDuration() (time.Duration, error) {
	tok := p.peek()
	if tok.Type == TokenNumber {
		p.advance()
		val, err := strconv.ParseInt(tok.Literal, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("%w: invalid duration number '%s'", ErrInvalidSyntax, tok.Literal)
		}
		unitTok := p.advance()
		switch unitTok.Type {
		case TokenSecond:
			return time.Duration(val) * time.Second, nil
		case TokenMinute:
			return time.Duration(val) * time.Minute, nil
		case TokenHour:
			return time.Duration(val) * time.Hour, nil
		default:
			unitStr := strings.ToUpper(unitTok.Literal)
			switch unitStr {
			case "SECOND", "SECONDS", "S":
				return time.Duration(val) * time.Second, nil
			case "MINUTE", "MINUTES", "M":
				return time.Duration(val) * time.Minute, nil
			case "HOUR", "HOURS", "H":
				return time.Duration(val) * time.Hour, nil
			default:
				return 0, fmt.Errorf("%w: expected time unit (SECONDS, MINUTES, HOURS), got '%s'", ErrInvalidSyntax, unitTok.Literal)
			}
		}
	} else if tok.Type == TokenString || tok.Type == TokenIdentifier {
		p.advance()
		dur, err := time.ParseDuration(tok.Literal)
		if err != nil {
			return 0, fmt.Errorf("%w: invalid duration format '%s' (e.g. 10s, 1m, 1h)", ErrInvalidSyntax, tok.Literal)
		}
		return dur, nil
	}
	return 0, fmt.Errorf("%w: expected duration, got '%s'", ErrInvalidSyntax, tok.Literal)
}

func (p *Parser) parseSelect() (*SelectStmt, error) {
	// SELECT
	if err := p.expect(TokenSelect); err != nil {
		return nil, err
	}

	var cols []string
	if p.peek().Type == TokenAsterisk {
		p.advance()
		cols = []string{"*"}
	} else {
		for {
			tok := p.advance()
			if tok.Type != TokenIdentifier {
				return nil, fmt.Errorf("%w: expected column identifier in SELECT", ErrInvalidSyntax)
			}
			cols = append(cols, tok.Literal)
			if p.peek().Type == TokenComma {
				p.advance()
				continue
			}
			break
		}
	}

	// FROM
	if err := p.expect(TokenFrom); err != nil {
		return nil, err
	}

	fromTok := p.advance()
	if fromTok.Type != TokenIdentifier {
		return nil, fmt.Errorf("%w: expected table/view name after FROM", ErrInvalidSyntax)
	}
	fromName := fromTok.Literal

	whereCol, whereVal := "", ""
	if p.peek().Type == TokenWhere {
		p.advance()
		colTok := p.advance()
		whereCol = colTok.Literal

		if err := p.expect(TokenEquals); err != nil {
			return nil, err
		}

		valTok := p.advance()
		whereVal = valTok.Literal
	}

	limit := 100
	if p.peek().Type == TokenLimit {
		p.advance()
		numTok := p.advance()
		if parsed, err := strconv.Atoi(numTok.Literal); err == nil && parsed > 0 {
			limit = parsed
		}
	}

	if p.peek().Type == TokenSemicolon {
		p.advance()
	}

	return &SelectStmt{
		Columns:  cols,
		From:     fromName,
		WhereCol: whereCol,
		WhereVal: whereVal,
		Limit:    limit,
	}, nil
}

func isAggregateFunc(fn string) bool {
	switch strings.ToLower(fn) {
	case "count", "sum", "avg", "min", "max":
		return true
	default:
		return false
	}
}

func (p *Parser) peek() Token {
	if p.pos >= p.length {
		return Token{Type: TokenEOF, Literal: ""}
	}
	return p.tokens[p.pos]
}

func (p *Parser) advance() Token {
	tok := p.peek()
	if p.pos < p.length {
		p.pos++
	}
	return tok
}

func (p *Parser) expect(t TokenType) error {
	tok := p.peek()
	if tok.Type != t {
		return fmt.Errorf("%w: expected token %v, got '%s'", ErrInvalidSyntax, t, tok.Literal)
	}
	p.advance()
	return nil
}
