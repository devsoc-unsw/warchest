package authz

import (
	"context"
	"errors"
	"fmt"
	"io"

	v1 "github.com/authzed/authzed-go/proto/authzed/api/v1"
	"github.com/authzed/authzed-go/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

/*
resourceType - The type of 'thing' being accessed, eg. document
resourceID - The ID of a specific 'thing'
relation - How the subject is connected to the resource, eg. viewer / editor / owner
subjectType - The kind of 'thing' that has access, eg. user / director / subcom
subjectID - The ID for that specific 'thing'
*/

// Service answers permission questions through spicedb through private spicedb
// calls
type Service struct {
	client *authzed.Client
}

func NewService(client *authzed.Client) *Service {
	return &Service{client: client}
}

// writes a relationship between an object and subject
func (s *Service) writeRelationship(
	ctx context.Context, resource object, rel relation, subject object,
) error {
	return s.updateRelationship(
		ctx, v1.RelationshipUpdate_OPERATION_TOUCH, resource, rel, subject,
	)
}

// deleteRelationship removes a relationship, removing one that does not exist
// is not an error
func (s *Service) deleteRelationship(
	ctx context.Context, resource object, rel relation, subject object,
) error {
	return s.updateRelationship(
		ctx, v1.RelationshipUpdate_OPERATION_DELETE, resource, rel, subject,
	)
}

func (s *Service) updateRelationship(
	ctx context.Context,
	operation v1.RelationshipUpdate_Operation,
	resource object, rel relation, subject object,
) error {
	if resource.id == "" || subject.id == "" {
		return errEmptyID
	}
	_, err := s.client.WriteRelationships(ctx, &v1.WriteRelationshipsRequest{
		Updates: []*v1.RelationshipUpdate{{
			Operation: operation,
			Relationship: &v1.Relationship{
				Resource: objectRef(resource),
				Relation: string(rel),
				Subject:  subjectRef(subject),
			},
		}},
	})
	if err != nil {
		return fmt.Errorf("update %s on %s: %w", rel, resource.kind, err)
	}
	return nil
}

// createResource writes all of a new resource's relationships in one go, so it
// can't end up half linked. Returns ErrAlreadyExists if it has any already
func (s *Service) createResource(
	ctx context.Context, resource object, links map[relation]object,
) error {
	if resource.id == "" {
		return errEmptyID
	}
	var updates []*v1.RelationshipUpdate
	for rel, subject := range links {
		if subject.id == "" {
			return errEmptyID
		}
		updates = append(updates, &v1.RelationshipUpdate{
			Operation: v1.RelationshipUpdate_OPERATION_CREATE,
			Relationship: &v1.Relationship{
				Resource: objectRef(resource),
				Relation: string(rel),
				Subject:  subjectRef(subject),
			},
		})
	}
	_, err := s.client.WriteRelationships(ctx, &v1.WriteRelationshipsRequest{
		Updates: updates,
		OptionalPreconditions: []*v1.Precondition{{
			Operation: v1.Precondition_OPERATION_MUST_NOT_MATCH,
			Filter: &v1.RelationshipFilter{
				ResourceType:       string(resource.kind),
				OptionalResourceId: resource.id,
			},
		}},
	})
	if status.Code(err) == codes.FailedPrecondition {
		return fmt.Errorf("create %s: %w", resource.kind, ErrAlreadyExists)
	}
	if err != nil {
		return fmt.Errorf("create %s: %w", resource.kind, err)
	}
	return nil
}

// checkPermission reports whether subject has permission on resource
func (s *Service) checkPermission(
	ctx context.Context, resource object, permission string, subject object,
) (bool, error) {
	if resource.id == "" || subject.id == "" {
		return false, errEmptyID
	}
	result, err := s.client.CheckPermission(ctx, &v1.CheckPermissionRequest{
		Resource:    objectRef(resource),
		Permission:  string(permission),
		Subject:     subjectRef(subject),
		Consistency: fullyConsistent(),
	})
	if err != nil {
		return false, fmt.Errorf("check %s on %s: %w", permission, resource.kind, err)
	}
	return result.Permissionship ==
		v1.CheckPermissionResponse_PERMISSIONSHIP_HAS_PERMISSION, nil
}

// Returns a list of relationships which match a certain filter
// Example: Who are the treasurers? What relationships exist for
// a certain resource?
func (s *Service) readSubjects(
	ctx context.Context, resource object, rel relation,
) ([]string, error) {

	if resource.id == "" {
		return nil, errEmptyID
	}
	stream, err := s.client.ReadRelationships(ctx, &v1.ReadRelationshipsRequest{
		RelationshipFilter: &v1.RelationshipFilter{
			ResourceType:       string(resource.kind),
			OptionalResourceId: resource.id,
			OptionalRelation:   string(rel),
		},
		Consistency: fullyConsistent(),
	})
	if err != nil {
		return nil, fmt.Errorf("read %s on %s: %w", rel, resource.kind, err)
	}
	return collectIDs(stream.Recv, func(r *v1.ReadRelationshipsResponse) string {
		return r.Relationship.Subject.Object.ObjectId
	})
}

// Returns a list of resources where resources of type X can subject
// Y access via permission Z
// Example: What events can the treasurer bob view?
func (s *Service) lookupResources(
	ctx context.Context, kind objectType, permission string, subject object,
) ([]string, error) {
	if subject.id == "" {
		return nil, errEmptyID
	}
	stream, err := s.client.LookupResources(ctx, &v1.LookupResourcesRequest{
		ResourceObjectType: string(kind),
		Permission:         string(permission),
		Subject:            subjectRef(subject),
		Consistency:        fullyConsistent(),
	})
	if err != nil {
		return nil, fmt.Errorf("look up %s with %s: %w", kind, permission, err)
	}
	return collectIDs(stream.Recv, func(r *v1.LookupResourcesResponse) string {
		return r.ResourceObjectId
	})
}

// Returns a list of subjects where subject X can access resource Y
// via permission Z
// Example: Who can currently view a budget?
func (s *Service) lookupSubjects(
	ctx context.Context, resource object, permission string, kind objectType,
) ([]string, error) {
	if resource.id == "" {
		return nil, errEmptyID
	}
	stream, err := s.client.LookupSubjects(ctx, &v1.LookupSubjectsRequest{
		Resource:          objectRef(resource),
		Permission:        string(permission),
		SubjectObjectType: string(kind),
		Consistency:       fullyConsistent(),
	})
	if err != nil {
		return nil, fmt.Errorf("look up %s with %s: %w", kind, permission, err)
	}
	return collectIDs(stream.Recv, func(r *v1.LookupSubjectsResponse) string {
		return r.Subject.SubjectObjectId
	})
}

// collectIDs reads a SpiceDB stream to the end and returns the ID in each message
func collectIDs[T any](recv func() (T, error), id func(T) string) ([]string, error) {
	ids := []string{}
	for {
		message, err := recv()
		if errors.Is(err, io.EOF) {
			return ids, nil
		}
		if err != nil {
			return nil, fmt.Errorf("read SpiceDB stream: %w", err)
		}
		ids = append(ids, id(message))
	}
}

func objectRef(o object) *v1.ObjectReference {
	return &v1.ObjectReference{ObjectType: string(o.kind), ObjectId: o.id}
}

func subjectRef(o object) *v1.SubjectReference {
	return &v1.SubjectReference{Object: objectRef(o)}
}

// fullyConsistent makes data as fresh as possible, we don't have much traffic
// so this shouldnt be too expensive
func fullyConsistent() *v1.Consistency {
	return &v1.Consistency{
		Requirement: &v1.Consistency_FullyConsistent{FullyConsistent: true},
	}
}
