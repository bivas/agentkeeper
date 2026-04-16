// Package jwtissuer provides in-process JWT signing for OpenBao auth bootstrap.
//
// Supported algorithms: RS256, ES256, HS256.
// PEM key bytes are zeroed after parsing to minimize exposure in memory.
package jwtissuer
