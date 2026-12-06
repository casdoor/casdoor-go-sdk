// Copyright 2026 The Casdoor Authors. All Rights Reserved.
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
	"strings"

	"github.com/golang-jwt/jwt/v4"
)

type ActClaim struct {
	Sub      string    `json:"sub"`
	ClientId string    `json:"client_id,omitempty"`
	Agent    string    `json:"agent,omitempty"`
	Act      *ActClaim `json:"act,omitempty"`
}

type McpIdentityClaims struct {
	TokenType         string    `json:"tokenType"`
	McpServer         string    `json:"mcp_server"`
	TraceId           string    `json:"trace_id"`
	Tool              string    `json:"tool,omitempty"`
	Azp               string    `json:"azp,omitempty"`
	Agent             string    `json:"agent,omitempty"`
	Act               *ActClaim `json:"act,omitempty"`
	Owner             string    `json:"owner,omitempty"`
	Name              string    `json:"name,omitempty"`
	PreferredUsername string    `json:"preferred_username,omitempty"`
	DisplayName       string    `json:"displayName,omitempty"`
	Email             string    `json:"email,omitempty"`
	Groups            []string  `json:"groups,omitempty"`
	Roles             []string  `json:"roles,omitempty"`
	jwt.RegisteredClaims
}

// ParseMcpIdentityToken verifies the identity token that the Casdoor MCP gateway attaches to the requests it forwards
// to an MCP server. If audience is not empty, it must be one of the token's audiences (the MCP server's URL).
func (c *Client) ParseMcpIdentityToken(token string, audience string) (*McpIdentityClaims, error) {
	token = strings.TrimSpace(token)
	if len(token) > 7 && strings.EqualFold(token[:7], "Bearer ") {
		token = strings.TrimSpace(token[7:])
	}

	claims := &McpIdentityClaims{}
	t, err := jwt.ParseWithClaims(token, claims, c.getJwtPublicKey)
	if err != nil {
		return nil, err
	}
	if !t.Valid || claims.ExpiresAt == nil {
		return nil, fmt.Errorf("invalid MCP identity token")
	}

	if claims.TokenType != "mcp-identity" {
		return nil, fmt.Errorf("invalid token type: %s, expected: mcp-identity", claims.TokenType)
	}
	if audience != "" && !claims.VerifyAudience(audience, true) {
		return nil, fmt.Errorf("the MCP identity token is not issued for the audience: %s", audience)
	}

	return claims, nil
}
