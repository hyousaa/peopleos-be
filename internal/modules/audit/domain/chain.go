package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

type chainEntry struct {
	ID          string  `json:"id"`
	TenantID    string  `json:"tenant_id"`
	OccurredAt  string  `json:"occurred_at"`
	ActorUserID *string `json:"actor_user_id"`
	Action      string  `json:"action"`
	EntityType  string  `json:"entity_type"`
	EntityID    *string `json:"entity_id"`
	Before      *string `json:"before"`
	After       *string `json:"after"`
	RequestID   *string `json:"request_id"`
	IP          *string `json:"ip"`
}

// CanonicalEntry renders the bytes that are hashed. Fields are serialised by a
// struct so the order is stable across writes and verification.
func CanonicalEntry(id, tenantID, occurredAt string, actorUserID *string, action, entityType string,
	entityID *string, before, after, requestID, ip *string) ([]byte, error) {
	return json.Marshal(chainEntry{
		ID: id, TenantID: tenantID, OccurredAt: occurredAt, ActorUserID: actorUserID,
		Action: action, EntityType: entityType, EntityID: entityID,
		Before: before, After: after, RequestID: requestID, IP: ip,
	})
}

// Digest chains an entry to its predecessor.
func Digest(previous string, canonical []byte) string {
	sum := sha256.Sum256(append([]byte(previous+"|"), canonical...))
	return hex.EncodeToString(sum[:])
}
