package authz

import "errors"

// This file defines permissions, objects and relations types defined
// in the spicedb file for type safety

// Types are separated here so compiler catches swaps in
// parameters
type (
	UserID          string
	BudgetID        string
	OrgID           string
	ReimbursementID string
	// CallerID is the logged-in user making the request
	CallerID string
)

// object holds the type and id
type object struct {
	kind objectType
	id   string
}

func userObject(id UserID) object     { return object{typeUser, string(id)} }
func budgetObject(id BudgetID) object { return object{typeBudget, string(id)} }
func orgObject(id OrgID) object       { return object{typeOrg, string(id)} }
func reimbursementObject(id ReimbursementID) object {
	return object{typeReimbursement, string(id)}
}

type BudgetPermission string

// Permission types defined by spicedb schema
const (
	PermissionView           BudgetPermission = "view"
	PermissionViewFinances   BudgetPermission = "view_finances"
	PermissionViewBoards     BudgetPermission = "view_boards"
	PermissionManage         BudgetPermission = "manage"
	PermissionManageFinances BudgetPermission = "manage_finances"
	PermissionManageItems    BudgetPermission = "manage_items"
	PermissionManageMembers  BudgetPermission = "manage_members"
	PermissionCreateRequest  BudgetPermission = "create_request"
	PermissionCreateBudget   BudgetPermission = "create_budget"
	PermissionAssignManager  BudgetPermission = "assign_manager"
	PermissionArchive        BudgetPermission = "archive"
	PermissionUnarchive      BudgetPermission = "unarchive"
)

// ReimbursementPermission is separate from BudgetPermission so the compiler
// catches a reimbursement permission being checked on a budget
type ReimbursementPermission string

const (
	ReimbursementView    ReimbursementPermission = "view_request"
	ReimbursementCancel  ReimbursementPermission = "cancel"
	ReimbursementApprove ReimbursementPermission = "approve"
)

type objectType string

// Object types defined by spicedb schema
const (
	typeUser          objectType = "user"
	typeOrg           objectType = "ambush/org"
	typeBudget        objectType = "warchest/budget"
	typeReimbursement objectType = "warchest/reimbursement"
)

// relation types defined by the schema file
type relation string

const (
	relationOrg      relation = "org"
	relationManager  relation = "manager"
	relationMember   relation = "member"
	relationArchived relation = "archived"

	// on reimbursements
	relationBudget    relation = "budget"
	relationRequester relation = "requester"
)

const everyone = "*"

// errors
var ErrForbidden = errors.New("permission denied")
var ErrAlreadyExists = errors.New("already exists")
var errEmptyID = errors.New("ID cannot be empty")
