// Copyright 2021 The Casdoor Authors. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package casdoorsdk

import (
	"fmt"

	"github.com/golang-jwt/jwt/v4"
)

type Claims struct {
	User
	TokenType string `json:"tokenType,omitempty"`
	Nonce     string `json:"nonce,omitempty"`
	Tag       string `json:"tag"`
	Scope     string `json:"scope,omitempty"`
	// the `azp` (Authorized Party) claim. Optional. See https://openid.net/specs/openid-connect-core-1_0.html#IDToken
	Azp      string `json:"azp,omitempty"`
	Provider string `json:"provider,omitempty"`

	SigninMethod string `json:"signinMethod,omitempty"`
	jwt.RegisteredClaims
}

// IsRefreshToken returns true if the token is a refresh token.
// Casdoor emits the claim as "tokenType" for the JWT, JWT-Empty and JWT-Standard
// formats, and as "TokenType" for JWT-Custom. Both land in TokenType, because
// encoding/json falls back to a case-insensitive match when no tag matches exactly.
func (c Claims) IsRefreshToken() bool {
	return c.TokenType == "refresh-token"
}

func (c *Client) ParseJwtToken(token string) (*Claims, error) {
	t, err := jwt.ParseWithClaims(token, &Claims{}, c.getJwtPublicKey)

	if t != nil {
		if claims, ok := t.Claims.(*Claims); ok && t.Valid {
			return claims, nil
		}
	}

	return nil, err
}

func (c *Client) getJwtPublicKey(token *jwt.Token) (interface{}, error) {
	switch token.Method.Alg() {
	case jwt.SigningMethodES256.Alg(), jwt.SigningMethodES384.Alg(), jwt.SigningMethodES512.Alg():
		return jwt.ParseECPublicKeyFromPEM([]byte(c.Certificate))
	case jwt.SigningMethodRS256.Alg(), jwt.SigningMethodRS384.Alg(), jwt.SigningMethodRS512.Alg():
		return jwt.ParseRSAPublicKeyFromPEM([]byte(c.Certificate))
	default:
		if isPqcAlgorithm(token.Method.Alg()) {
			return parsePqcPublicKey(c.Certificate, token.Method.Alg())
		}
		return nil, fmt.Errorf("unsupported signing method: %v", token.Header["alg"])
	}
}
