package usecase

import (
	"context"
	"errors"
	"net"
	"strings"

	"github.com/google/uuid"

	auditdomain "github.com/hyousaa/peopleos-be/internal/modules/audit/domain"
	auditport "github.com/hyousaa/peopleos-be/internal/modules/audit/port"
	"github.com/hyousaa/peopleos-be/internal/modules/workflow/domain"
	"github.com/hyousaa/peopleos-be/internal/modules/workflow/port"
	"github.com/hyousaa/peopleos-be/internal/platform/database"
	"github.com/hyousaa/peopleos-be/internal/platform/ids"
)

type Service struct {
	repo    port.Repository
	auditor auditport.Writer
	tx      database.Transactor
}

func NewService(repo port.Repository, auditor auditport.Writer, tx database.Transactor) *Service {
	return &Service{repo: repo, auditor: auditor, tx: tx}
}

func (s *Service) Configure(ctx context.Context, tenantID, actorID uuid.UUID, name string, rules []string, requestID string, ip net.IP) (domain.Version, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return domain.Version{}, domain.ErrInvalidName
	}
	if len(rules) == 0 {
		return domain.Version{}, domain.ErrNoSteps
	}
	var version domain.Version
	err := s.tx.WithinTx(ctx, func(q database.Querier) error {
		definition, err := s.repo.FindDefinitionByName(ctx, q, tenantID, name)
		created := false
		if errors.Is(err, domain.ErrDefinitionNotFound) {
			definition = domain.Definition{ID: ids.New(), TenantID: tenantID, Name: name}
			if err := s.repo.CreateDefinition(ctx, q, definition); err != nil {
				return err
			}
			created = true
		} else if err != nil {
			return err
		}
		if created {
			entity := definition.ID
			if err := s.auditor.Write(ctx, q, auditdomain.Event{
				TenantID: tenantID, ActorUserID: &actorID, Action: "workflow.definition_created",
				EntityType: "workflow_definition", EntityID: &entity,
				After: map[string]any{"name": definition.Name}, RequestID: requestID, IP: ip,
			}); err != nil {
				return err
			}
		}

		steps, err := s.buildSteps(ctx, q, tenantID, rules)
		if err != nil {
			return err
		}
		number, err := s.repo.NextVersionNumber(ctx, q, definition.ID)
		if err != nil {
			return err
		}
		version = domain.Version{ID: ids.New(), TenantID: tenantID, DefinitionID: definition.ID, Number: number, Steps: steps}
		if err := s.repo.CreateVersion(ctx, q, version); err != nil {
			return err
		}
		entity := version.ID
		return s.auditor.Write(ctx, q, auditdomain.Event{
			TenantID: tenantID, ActorUserID: &actorID, Action: "workflow.version_created",
			EntityType: "workflow_version", EntityID: &entity,
			After: map[string]any{
				"definition_id": definition.ID,
				"version":       version.Number,
				"steps":         rules,
			},
			RequestID: requestID, IP: ip,
		})
	})
	return version, err
}

func (s *Service) Activate(ctx context.Context, tenantID, actorID, definitionID uuid.UUID, number int, requestID string, ip net.IP) (domain.Version, error) {
	var version domain.Version
	err := s.tx.WithinTx(ctx, func(q database.Querier) error {
		var err error
		version, err = s.repo.GetVersionByNumber(ctx, q, tenantID, definitionID, number)
		if err != nil {
			return err
		}
		if err := s.repo.ActivateVersion(ctx, q, tenantID, definitionID, version.ID); err != nil {
			return err
		}
		version.IsActive = true
		entity := version.ID
		return s.auditor.Write(ctx, q, auditdomain.Event{
			TenantID: tenantID, ActorUserID: &actorID, Action: "workflow.version_activated",
			EntityType: "workflow_version", EntityID: &entity,
			After:     map[string]any{"definition_id": definitionID, "version": version.Number},
			RequestID: requestID, IP: ip,
		})
	})
	return version, err
}

func (s *Service) List(ctx context.Context, q database.Querier, tenantID uuid.UUID) ([]domain.Definition, error) {
	definitions, err := s.repo.ListDefinitions(ctx, q, tenantID)
	if err != nil {
		return nil, err
	}
	for i := range definitions {
		versions, err := s.repo.ListVersions(ctx, q, tenantID, definitions[i].ID)
		if err != nil {
			return nil, err
		}
		for j := range versions {
			steps, err := s.repo.StepsForVersion(ctx, q, tenantID, versions[j].ID)
			if err != nil {
				return nil, err
			}
			versions[j].Steps = steps
		}
		definitions[i].Versions = versions
	}
	return definitions, nil
}

func (s *Service) buildSteps(ctx context.Context, q database.Querier, tenantID uuid.UUID, rules []string) ([]domain.Step, error) {
	steps := make([]domain.Step, 0, len(rules))
	for i, rule := range rules {
		rule = strings.TrimSpace(rule)
		kind, value, err := ParseRule(rule)
		if err != nil {
			return nil, err
		}
		switch kind {
		case "role":
			ok, err := s.repo.RoleActive(ctx, q, tenantID, value)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, domain.ErrRuleUnresolvable
			}
		case "user":
			userID, err := uuid.Parse(value)
			if err != nil {
				return nil, domain.ErrRuleInvalid
			}
			ok, err := s.repo.UserExists(ctx, q, tenantID, userID)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, domain.ErrRuleUnresolvable
			}
		}
		steps = append(steps, domain.Step{ID: ids.New(), Order: i + 1, Rule: rule, RuleKind: kind})
	}
	return steps, nil
}

func ParseRule(rule string) (kind, value string, err error) {
	switch {
	case rule == "manager":
		return "manager", "", nil
	case strings.HasPrefix(rule, "role:"):
		value = strings.TrimSpace(strings.TrimPrefix(rule, "role:"))
		if value == "" {
			return "", "", domain.ErrRuleInvalid
		}
		return "role", value, nil
	case strings.HasPrefix(rule, "user:"):
		value = strings.TrimSpace(strings.TrimPrefix(rule, "user:"))
		if value == "" {
			return "", "", domain.ErrRuleInvalid
		}
		return "user", value, nil
	default:
		return "", "", domain.ErrRuleInvalid
	}
}
