package authz

import "context"

// CheckBudget checks whether a user has a permission on a budget
// Example: can bob manage the finances of the snack budget?
func (s *Service) CheckBudget(
	ctx context.Context, caller CallerID, permission BudgetPermission, budget BudgetID,
) error {
	allowed, err := s.checkPermission(
		ctx, budgetObject(budget), string(permission), userObject(UserID(caller)),
	)
	if err != nil {
		return err
	}
	if !allowed {
		return ErrForbidden
	}
	return nil
}

// LinkBudgetOrg connects a budget to its org, giving the org's execs
// access to the budget
// should only be called within the warchest app
func (s *Service) LinkBudgetOrg(
	ctx context.Context, budget BudgetID, org OrgID,
) error {
	return s.writeRelationship(
		ctx, budgetObject(budget), relationOrg, orgObject(org),
	)
}

// AddBudgetMember adds a member to a budget with viewing permissions
func (s *Service) AddBudgetMember(
	ctx context.Context, caller CallerID, budget BudgetID, user UserID,
) error {
	// caller needs the 'manage_members' permission
	err := s.CheckBudget(ctx, caller, PermissionManageMembers, budget)
	if err != nil {
		return err
	}
	return s.writeRelationship(
		ctx, budgetObject(budget), relationMember, userObject(user),
	)
}

// RemoveBudgetMember removes a member from a budget
func (s *Service) RemoveBudgetMember(
	ctx context.Context, caller CallerID, budget BudgetID, user UserID,
) error {
	// caller needs the 'manage_members' permission
	err := s.CheckBudget(ctx, caller, PermissionManageMembers, budget)
	if err != nil {
		return err
	}
	return s.deleteRelationship(
		ctx, budgetObject(budget), relationMember, userObject(user),
	)
}

// AddBudgetManager adds a user to a budget with managing perms
// budgets can have multiple managers
// caller needs the 'assign_manager' permission
func (s *Service) AddBudgetManager(
	ctx context.Context, caller CallerID, budget BudgetID, user UserID,
) error {
	err := s.CheckBudget(ctx, caller, PermissionAssignManager, budget)
	if err != nil {
		return err
	}
	return s.writeRelationship(
		ctx, budgetObject(budget), relationManager, userObject(user),
	)
}

// RemoveBudgetManager removes a user from a budget's
// management position
func (s *Service) RemoveBudgetManager(
	ctx context.Context, caller CallerID, budget BudgetID, user UserID,
) error {
	// caller needs the 'assign_manager' permission
	err := s.CheckBudget(ctx, caller, PermissionAssignManager, budget)
	if err != nil {
		return err
	}
	return s.deleteRelationship(
		ctx, budgetObject(budget), relationManager, userObject(user),
	)
}

// ArchiveBudget blocks changes to a budget for everyone and puts
// the budget into an archive, which can still be viewed
func (s *Service) ArchiveBudget(
	ctx context.Context, caller CallerID, budget BudgetID,
) error {
	// caller needs the 'archive' permission
	err := s.CheckBudget(ctx, caller, PermissionArchive, budget)
	if err != nil {
		return err
	}
	return s.writeRelationship(
		ctx, budgetObject(budget), relationArchived, userObject(everyone),
	)
}

// UnarchiveBudget moves a budget out of an archive
func (s *Service) UnarchiveBudget(
	ctx context.Context, caller CallerID, budget BudgetID,
) error {
	err := s.CheckBudget(ctx, caller, PermissionUnarchive, budget)
	if err != nil {
		return err
	}
	return s.deleteRelationship(
		ctx, budgetObject(budget), relationArchived, userObject(everyone),
	)
}

// ListBudgetMembers returns the members in a budget, ignoring managers and execs
func (s *Service) ListBudgetMembers(
	ctx context.Context, caller CallerID, budget BudgetID,
) ([]UserID, error) {
	// caller needs the 'view' permission
	err := s.CheckBudget(ctx, caller, PermissionView, budget)
	if err != nil {
		return nil, err
	}
	ids, err := s.readSubjects(ctx, budgetObject(budget), relationMember)
	return convertIDs[UserID](ids), err
}

// ListBudgetManagers returns the managers of an event
func (s *Service) ListBudgetManagers(
	ctx context.Context, caller CallerID, budget BudgetID,
) ([]UserID, error) {
	// caller requires the 'view' permission
	err := s.CheckBudget(ctx, caller, PermissionView, budget)
	if err != nil {
		return nil, err
	}
	ids, err := s.readSubjects(ctx, budgetObject(budget), relationManager)
	return convertIDs[UserID](ids), err
}

// ListBudgetsForUser returns every budget a user has a permission on
// Example: which budgets can bob view?
func (s *Service) ListBudgetsForUser(
	ctx context.Context, user UserID, permission BudgetPermission,
) ([]BudgetID, error) {
	ids, err := s.lookupResources(ctx, typeBudget, string(permission), userObject(user))
	return convertIDs[BudgetID](ids), err
}

// ListUsersWithPermission returns every user who has a permission on a budget
// Example: who can view the snack budget?
func (s *Service) ListUsersWithPermission(
	ctx context.Context, caller CallerID, budget BudgetID, permission BudgetPermission,
) ([]UserID, error) {
	err := s.CheckBudget(ctx, caller, PermissionView, budget)
	if err != nil {
		return nil, err
	}
	ids, err := s.lookupSubjects(
		ctx,
		budgetObject(budget),
		string(permission),
		typeUser)
	return convertIDs[UserID](ids), err
}

// CreateReimbursement connects a new reimbursement to its budget and makes the
// caller its requester
// Returns ErrAlreadyExists if the reimbursement is already connected
func (s *Service) CreateReimbursement(
	ctx context.Context, caller CallerID,
	reimbursement ReimbursementID, budget BudgetID,
) error {
	// caller needs the 'create_request' permission on the budget
	err := s.CheckBudget(ctx, caller, PermissionCreateRequest, budget)
	if err != nil {
		return err
	}
	return s.createResource(
		ctx, reimbursementObject(reimbursement), map[relation]object{
			relationBudget:    budgetObject(budget),
			relationRequester: userObject(UserID(caller)),
		},
	)
}

// CheckReimbursement checks whether a user has a permission on a reimbursement
// Example: can bob approve this reimbursement?
func (s *Service) CheckReimbursement(
	ctx context.Context, caller CallerID,
	permission ReimbursementPermission, reimbursement ReimbursementID,
) error {
	allowed, err := s.checkPermission(
		ctx, reimbursementObject(reimbursement),
		string(permission), userObject(UserID(caller)),
	)
	if err != nil {
		return err
	}
	if !allowed {
		return ErrForbidden
	}
	return nil
}

// ListReimbursementsForUser returns every reimbursement a user has a
// permission on
// Example: which reimbursements can bob view?
func (s *Service) ListReimbursementsForUser(
	ctx context.Context, user UserID, permission ReimbursementPermission,
) ([]ReimbursementID, error) {
	ids, err := s.lookupResources(
		ctx, typeReimbursement, string(permission), userObject(user),
	)
	return convertIDs[ReimbursementID](ids), err
}

// converts ids into one of the listed id types
func convertIDs[T ~string](ids []string) []T {
	converted := make([]T, len(ids))
	for i, id := range ids {
		converted[i] = T(id)
	}
	return converted
}
