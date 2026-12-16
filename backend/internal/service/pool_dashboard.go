package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var (
	ErrPoolDashboardDenied        = errors.New("pool dashboard access denied")
	ErrPoolDashboardBodyDenied    = errors.New("pool dashboard body access denied")
	ErrPoolDashboardNoAccount     = errors.New("pool dashboard group must contain exactly one account")
	ErrPoolDashboardBadInput      = errors.New("invalid pool dashboard input")
	ErrPoolDashboardUpstream      = errors.New("pool dashboard upstream unavailable")
	ErrPoolDashboardNotFound      = errors.New("pool dashboard record not found")
	ErrPoolDashboardBadGrant      = errors.New("invalid pool dashboard grant")
	ErrPoolDashboardAccountConfig = errors.New("pool dashboard requires one token5 account with valid credentials")
)

const (
	PoolDashboardGroupName     = "ccmax纯血号池"
	poolDashboardUpstreamHost  = "vm.token5.vip"
	poolDashboardResponseLimit = 8 << 20
)

type PoolDashboardAccess struct {
	GroupID   int64  `json:"group_id"`
	GroupName string `json:"group_name"`
	AllowBody bool   `json:"allow_body"`
}

type PoolDashboardGrantUser struct {
	UserID    int64  `json:"user_id"`
	Email     string `json:"email"`
	Username  string `json:"username"`
	AllowBody bool   `json:"allow_body"`
}

type PoolDashboardGrantRepository interface {
	ListAccessByUser(ctx context.Context, userID int64) ([]PoolDashboardAccess, error)
	HasAccess(ctx context.Context, groupID, userID int64) (bool, bool, error)
	ListGrantedUsers(ctx context.Context, groupID int64) ([]PoolDashboardGrantUser, error)
	ReplaceGrants(ctx context.Context, groupID int64, userIDs, allowBodyUserIDs []int64) error
}

// PoolDashboardRequestLookup resolves a platform-local request ID only within the
// authenticated user's selected group, preventing request-ID probing across users.
type PoolDashboardRequestLookup interface {
	FindUpstreamRequestID(ctx context.Context, requestID string, userID, groupID int64) (string, bool, error)
}

type PoolDashboardGroupRequestLookup interface {
	FindUpstreamRequestIDInGroup(ctx context.Context, requestID string, groupID int64) (string, bool, error)
}

type PoolDashboardService struct {
	grantRepo   PoolDashboardGrantRepository
	accountRepo AccountRepository
	groupRepo   GroupRepository
	usageRepo   UsageLogRepository
	client      *http.Client
}

func NewPoolDashboardService(grantRepo PoolDashboardGrantRepository, accountRepo AccountRepository, groupRepo GroupRepository, usageRepo UsageLogRepository) *PoolDashboardService {
	return &PoolDashboardService{
		grantRepo:   grantRepo,
		accountRepo: accountRepo,
		groupRepo:   groupRepo,
		usageRepo:   usageRepo,
		client: &http.Client{
			Timeout:       20 * time.Second,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (s *PoolDashboardService) ListAccess(ctx context.Context, userID int64, isAdmin bool) ([]PoolDashboardAccess, error) {
	if isAdmin {
		groups, err := s.groupRepo.ListActive(ctx)
		if err != nil {
			return nil, err
		}
		for _, group := range groups {
			if group.Name == PoolDashboardGroupName {
				return []PoolDashboardAccess{{GroupID: group.ID, GroupName: group.Name, AllowBody: true}}, nil
			}
		}
		return []PoolDashboardAccess{}, nil
	}

	access, err := s.grantRepo.ListAccessByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	filtered := make([]PoolDashboardAccess, 0, len(access))
	for _, item := range access {
		if item.GroupName == PoolDashboardGroupName {
			filtered = append(filtered, item)
		}
	}
	return filtered, nil
}

func (s *PoolDashboardService) ListGrantedUsers(ctx context.Context, groupID int64) ([]PoolDashboardGrantUser, error) {
	if err := s.requireGroup(ctx, groupID); err != nil {
		return nil, err
	}
	return s.grantRepo.ListGrantedUsers(ctx, groupID)
}

func (s *PoolDashboardService) ReplaceGrants(ctx context.Context, groupID int64, userIDs, allowBodyUserIDs []int64) error {
	if err := s.requireGroup(ctx, groupID); err != nil {
		return err
	}
	if len(userIDs) > 0 {
		account, err := s.singleAccount(ctx, groupID)
		if err != nil {
			return err
		}
		if err := validatePoolDashboardAccountCredentials(account); err != nil {
			return err
		}
	}
	if len(userIDs) > 2000 || len(allowBodyUserIDs) > 2000 || !uniquePositiveIDs(userIDs) || !uniquePositiveIDs(allowBodyUserIDs) {
		return ErrPoolDashboardBadGrant
	}
	allowed := make(map[int64]struct{}, len(userIDs))
	for _, id := range userIDs {
		allowed[id] = struct{}{}
	}
	for _, id := range allowBodyUserIDs {
		if _, ok := allowed[id]; !ok {
			return ErrPoolDashboardBadGrant
		}
	}
	return s.grantRepo.ReplaceGrants(ctx, groupID, userIDs, allowBodyUserIDs)
}

func uniquePositiveIDs(ids []int64) bool {
	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return false
		}
		if _, ok := seen[id]; ok {
			return false
		}
		seen[id] = struct{}{}
	}
	return true
}

func (s *PoolDashboardService) requireGroup(ctx context.Context, groupID int64) error {
	if groupID <= 0 {
		return ErrGroupNotFound
	}
	group, err := s.groupRepo.GetByID(ctx, groupID)
	if err != nil {
		return err
	}
	if group == nil || group.Name != PoolDashboardGroupName {
		return ErrGroupNotFound
	}
	return nil
}

func (s *PoolDashboardService) Usage(ctx context.Context, userID, groupID int64, fresh, isAdmin bool) (json.RawMessage, error) {
	if _, _, err := s.authorize(ctx, userID, groupID, false, isAdmin); err != nil {
		return nil, err
	}
	account, err := s.singleAccount(ctx, groupID)
	if err != nil {
		return nil, err
	}
	query := map[string]string(nil)
	if fresh {
		query = map[string]string{"fresh": "1"}
	}
	return s.getUpstreamJSON(ctx, account, "/api/accounts/usage", query)
}

func (s *PoolDashboardService) Trace(ctx context.Context, userID, groupID int64, requestID string, includeBody, isAdmin bool) (json.RawMessage, error) {
	_, allowBody, err := s.authorize(ctx, userID, groupID, includeBody, isAdmin)
	if err != nil {
		return nil, err
	}
	if !validPoolRequestID(requestID) {
		return nil, ErrPoolDashboardBadInput
	}
	account, err := s.singleAccount(ctx, groupID)
	if err != nil {
		return nil, err
	}
	lookupID := requestID
	if lookup, ok := s.usageRepo.(PoolDashboardRequestLookup); ok {
		var mapped string
		var found bool
		var lookupErr error
		if isAdmin {
			if groupLookup, ok := s.usageRepo.(PoolDashboardGroupRequestLookup); ok {
				mapped, found, lookupErr = groupLookup.FindUpstreamRequestIDInGroup(ctx, requestID, groupID)
			} else {
				mapped, found, lookupErr = lookup.FindUpstreamRequestID(ctx, requestID, userID, groupID)
			}
		} else {
			mapped, found, lookupErr = lookup.FindUpstreamRequestID(ctx, requestID, userID, groupID)
		}
		if lookupErr != nil {
			return nil, lookupErr
		}
		if found && strings.TrimSpace(mapped) != "" {
			lookupID = strings.TrimSpace(mapped)
		}
	}
	if !validPoolRequestID(lookupID) {
		return nil, ErrPoolDashboardBadInput
	}

	if strings.HasPrefix(lookupID, "msg_") || strings.HasPrefix(lookupID, "req_") {
		messageTrace, traceErr := s.getUpstreamJSON(ctx, account, "/api/messages/"+lookupID, nil)
		if traceErr != nil {
			return nil, traceErr
		}
		requestIDFromTrace := firstTraceRequestID(messageTrace)
		if requestIDFromTrace == "" || !validPoolRequestID(requestIDFromTrace) || !includeBody {
			return messageTrace, nil
		}
		if !allowBody {
			return nil, ErrPoolDashboardBodyDenied
		}
		requestPath := "/api/requests/" + requestIDFromTrace
		requestDetails, detailErr := s.getUpstreamJSON(ctx, account, requestPath, map[string]string{"include": "body"})
		if detailErr != nil {
			return nil, detailErr
		}
		return wrapTraceResult(messageTrace, requestDetails), nil
	}
	query := map[string]string(nil)
	if includeBody {
		if !allowBody {
			return nil, ErrPoolDashboardBodyDenied
		}
		query = map[string]string{"include": "body"}
	}
	return s.getUpstreamJSON(ctx, account, "/api/requests/"+lookupID, query)
}

func (s *PoolDashboardService) authorize(ctx context.Context, userID, groupID int64, requireBody, isAdmin bool) (bool, bool, error) {
	if userID <= 0 {
		return false, false, ErrPoolDashboardDenied
	}
	if err := s.requireGroup(ctx, groupID); err != nil {
		return false, false, err
	}
	if isAdmin {
		return true, true, nil
	}
	allowed, allowBody, err := s.grantRepo.HasAccess(ctx, groupID, userID)
	if err != nil {
		return false, false, err
	}
	if !allowed {
		return false, false, ErrPoolDashboardDenied
	}
	if requireBody && !allowBody {
		return true, false, ErrPoolDashboardBodyDenied
	}
	return true, allowBody, nil
}

func (s *PoolDashboardService) singleAccount(ctx context.Context, groupID int64) (*Account, error) {
	accounts, err := s.accountRepo.ListByGroup(ctx, groupID)
	if err != nil {
		return nil, err
	}
	if len(accounts) != 1 {
		return nil, ErrPoolDashboardNoAccount
	}
	return &accounts[0], nil
}

func validatePoolDashboardBaseURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u == nil || u.Scheme != "https" || !strings.EqualFold(u.Hostname(), poolDashboardUpstreamHost) || (u.Port() != "" && u.Port() != "443") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return nil, ErrPoolDashboardUpstream
	}
	path := strings.TrimRight(u.EscapedPath(), "/")
	if path != "" && path != "/v1" && path != "/api" {
		return nil, ErrPoolDashboardUpstream
	}
	return &url.URL{Scheme: "https", Host: poolDashboardUpstreamHost}, nil
}

func validatePoolDashboardAccountCredentials(account *Account) error {
	if account == nil {
		return ErrPoolDashboardAccountConfig
	}
	if _, err := validatePoolDashboardBaseURL(account.GetCredential("base_url")); err != nil {
		return ErrPoolDashboardAccountConfig
	}
	apiKey := strings.TrimSpace(account.GetCredential("api_key"))
	if !strings.HasPrefix(apiKey, "sk-vm-") || strings.ContainsAny(apiKey, "\r\n") {
		return ErrPoolDashboardAccountConfig
	}
	return nil
}

func (s *PoolDashboardService) getUpstreamJSON(ctx context.Context, account *Account, path string, query map[string]string) (json.RawMessage, error) {
	if account == nil {
		return nil, ErrPoolDashboardNoAccount
	}
	base, err := validatePoolDashboardBaseURL(account.GetCredential("base_url"))
	if err != nil {
		return nil, err
	}
	apiKey := strings.TrimSpace(account.GetCredential("api_key"))
	if !strings.HasPrefix(apiKey, "sk-vm-") || strings.ContainsAny(apiKey, "\r\n") {
		return nil, ErrPoolDashboardUpstream
	}
	u := base.ResolveReference(&url.URL{Path: path})
	if len(query) > 0 {
		q := u.Query()
		for key, value := range query {
			q.Set(key, value)
		}
		u.RawQuery = q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, ErrPoolDashboardUpstream
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Accept", "application/json")
	client := s.client
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, ErrPoolDashboardUpstream
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, poolDashboardResponseLimit+1))
	if err != nil || len(body) > poolDashboardResponseLimit {
		return nil, ErrPoolDashboardUpstream
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrPoolDashboardNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, ErrPoolDashboardUpstream
	}
	var payload struct {
		OK   *bool           `json:"ok"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil || (payload.OK != nil && !*payload.OK) || len(payload.Data) == 0 || string(payload.Data) == "null" {
		return nil, ErrPoolDashboardUpstream
	}
	return payload.Data, nil
}

func validPoolRequestID(value string) bool {
	if len(value) == 0 || len(value) > 128 {
		return false
	}
	for i, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || (i > 0 && (r == '_' || r == '-' || r == '.' || r == ':')) {
			continue
		}
		return false
	}
	return true
}

func firstTraceRequestID(data json.RawMessage) string {
	var payload struct {
		Traces []struct {
			RequestID string `json:"requestId"`
		} `json:"traces"`
	}
	if json.Unmarshal(data, &payload) != nil || len(payload.Traces) == 0 {
		return ""
	}
	return payload.Traces[0].RequestID
}

func wrapTraceResult(trace, request json.RawMessage) json.RawMessage {
	result, err := json.Marshal(struct {
		Trace   json.RawMessage `json:"trace"`
		Request json.RawMessage `json:"request"`
	}{Trace: trace, Request: request})
	if err != nil {
		return json.RawMessage(fmt.Sprintf(`{"trace":%s}`, trace))
	}
	return result
}
