package auth

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type TokenManager struct {
	issuer     string
	audience   string
	accessTTL  time.Duration
	refreshTTL time.Duration

	privateKey ed25519.PrivateKey
	publicKey  ed25519.PublicKey
}

type ParsedToken struct {
	UserID       string
	Roles        []string
	Scopes       []string
	TokenVersion int
	ExpiresAt    time.Time
}

func NewTokenManagerWithSigningSecret(
	issuer,
	audience string,
	accessTTL,
	refreshTTL time.Duration,
	signingSecret string,
) (*TokenManager, error) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}

	if signingSecret != "" {
		seed := sha256.Sum256([]byte(signingSecret))
		privateKey = ed25519.NewKeyFromSeed(seed[:])
		publicKey = privateKey.Public().(ed25519.PublicKey)
	}

	return &TokenManager{
		issuer:     issuer,
		audience:   audience,
		accessTTL:  accessTTL,
		refreshTTL: refreshTTL,
		privateKey: privateKey,
		publicKey:  publicKey,
	}, nil
}

func (m *TokenManager) ParseAccessToken(accessToken string) (*ParsedToken, error) {
	parsedToken, err := jwt.Parse(
		accessToken,
		func(token *jwt.Token) (any, error) {
			if token.Method != jwt.SigningMethodEdDSA {
				return nil, errors.New("invalid signing method")
			}
			return m.publicKey, nil
		},
		jwt.WithIssuer(m.issuer),
		jwt.WithAudience(m.audience),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return nil, err
	}

	claims, ok := parsedToken.Claims.(jwt.MapClaims)
	if !ok {
		return nil, errors.New("invalid token claims")
	}

	userID, _ := claims["sub"].(string)
	if userID == "" {
		return nil, errors.New("missing sub")
	}

	roles := parseStringSlice(claims["roles"])
	scopes := parseStringSlice(claims["scopes"])
	tokenVersion, _ := claims["tv"].(float64)
	expUnix, _ := claims["exp"].(float64)

	return &ParsedToken{
		UserID:       userID,
		Roles:        roles,
		Scopes:       scopes,
		TokenVersion: int(tokenVersion),
		ExpiresAt:    time.Unix(int64(expUnix), 0).UTC(),
	}, nil
}

func parseStringSlice(value any) []string {
	if value == nil {
		return nil
	}
	input, ok := value.([]any)
	if !ok {
		return nil
	}
	result := make([]string, 0, len(input))
	for _, item := range input {
		if text, ok := item.(string); ok {
			result = append(result, text)
		}
	}
	return result
}
