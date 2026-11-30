package sqlparser

import (
	"fmt"
	"strings"
	"unicode"
)

// TokenType represents the classification of a lexical token.
type TokenType int

const (
	TokenEOF TokenType = iota
	TokenError
	TokenIdentifier
	TokenString
	TokenNumber

	// Keywords
	TokenCreate
	TokenMaterialized
	TokenView
	TokenWith
	TokenAs
	TokenSelect
	TokenFrom
	TokenGroup
	TokenBy
	TokenWhere
	TokenLimit
	TokenDrop

	// Window Keywords
	TokenTumbling
	TokenSliding
	TokenWindow
	TokenSlide
	TokenSecond
	TokenMinute
	TokenHour

	// Punctuations
	TokenAsterisk // *
	TokenComma    // ,
	TokenLParen   // (
	TokenRParen   // )
	TokenEquals   // =
	TokenSemicolon
)

// Token represents a single lexical token.
type Token struct {
	Type    TokenType
	Literal string
	Pos     int
}

var keywords = map[string]TokenType{
	"CREATE":       TokenCreate,
	"MATERIALIZED": TokenMaterialized,
	"VIEW":         TokenView,
	"WITH":         TokenWith,
	"AS":           TokenAs,
	"SELECT":       TokenSelect,
	"FROM":         TokenFrom,
	"GROUP":        TokenGroup,
	"BY":           TokenBy,
	"WHERE":        TokenWhere,
	"LIMIT":        TokenLimit,
	"DROP":         TokenDrop,
	"TUMBLING":     TokenTumbling,
	"SLIDING":      TokenSliding,
	"WINDOW":       TokenWindow,
	"SLIDE":        TokenSlide,
	"SECOND":       TokenSecond,
	"SECONDS":      TokenSecond,
	"MINUTE":       TokenMinute,
	"MINUTES":      TokenMinute,
	"HOUR":         TokenHour,
	"HOURS":        TokenHour,
}

// Lexer breaks a raw SQL query string into a stream of tokens.
type Lexer struct {
	input  string
	pos    int
	length int
}

// NewLexer creates a new Lexer instance.
func NewLexer(input string) *Lexer {
	return &Lexer{
		input:  input,
		pos:    0,
		length: len(input),
	}
}

// NextToken advances and returns the next token.
func (l *Lexer) NextToken() Token {
	l.skipWhitespace()

	if l.pos >= l.length {
		return Token{Type: TokenEOF, Literal: "", Pos: l.pos}
	}

	ch := l.input[l.pos]
	start := l.pos

	switch ch {
	case '*':
		l.pos++
		return Token{Type: TokenAsterisk, Literal: "*", Pos: start}
	case ',':
		l.pos++
		return Token{Type: TokenComma, Literal: ",", Pos: start}
	case '(':
		l.pos++
		return Token{Type: TokenLParen, Literal: "(", Pos: start}
	case ')':
		l.pos++
		return Token{Type: TokenRParen, Literal: ")", Pos: start}
	case '=':
		l.pos++
		return Token{Type: TokenEquals, Literal: "=", Pos: start}
	case ';':
		l.pos++
		return Token{Type: TokenSemicolon, Literal: ";", Pos: start}
	case '\'', '"':
		return l.readString(ch)
	default:
		if unicode.IsDigit(rune(ch)) {
			return l.readNumber()
		}
		if unicode.IsLetter(rune(ch)) || ch == '_' {
			return l.readIdentifier()
		}
		l.pos++
		return Token{Type: TokenError, Literal: string(ch), Pos: start}
	}
}

func (l *Lexer) skipWhitespace() {
	for l.pos < l.length && unicode.IsSpace(rune(l.input[l.pos])) {
		l.pos++
	}
}

func (l *Lexer) readString(quote byte) Token {
	start := l.pos
	l.pos++ // Skip opening quote
	valStart := l.pos

	for l.pos < l.length && l.input[l.pos] != quote {
		l.pos++
	}

	val := l.input[valStart:l.pos]
	if l.pos < l.length {
		l.pos++ // Skip closing quote
	}

	return Token{Type: TokenString, Literal: val, Pos: start}
}

func (l *Lexer) readNumber() Token {
	start := l.pos
	for l.pos < l.length && (unicode.IsDigit(rune(l.input[l.pos])) || l.input[l.pos] == '.') {
		l.pos++
	}
	return Token{Type: TokenNumber, Literal: l.input[start:l.pos], Pos: start}
}

func (l *Lexer) readIdentifier() Token {
	start := l.pos
	for l.pos < l.length {
		ch := rune(l.input[l.pos])
		if unicode.IsLetter(ch) || unicode.IsDigit(ch) || ch == '_' || ch == '.' {
			l.pos++
		} else {
			break
		}
	}

	lit := l.input[start:l.pos]
	upper := strings.ToUpper(lit)

	if tokenType, ok := keywords[upper]; ok {
		return Token{Type: tokenType, Literal: lit, Pos: start}
	}

	return Token{Type: TokenIdentifier, Literal: lit, Pos: start}
}

// Tokenize processes the entire input and returns a slice of all tokens.
func (l *Lexer) Tokenize() ([]Token, error) {
	var tokens []Token
	for {
		tok := l.NextToken()
		if tok.Type == TokenError {
			return nil, fmt.Errorf("unexpected character '%s' at position %d", tok.Literal, tok.Pos)
		}
		tokens = append(tokens, tok)
		if tok.Type == TokenEOF {
			break
		}
	}
	return tokens, nil
}
