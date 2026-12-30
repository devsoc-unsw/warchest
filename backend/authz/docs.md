# authz

`authz` decides who can do what to budgets and reimbursements in Warchest. It stores who is connected to what in [SpiceDB](https://authzed.com/docs), then answers questions like "can Bob approve this reimbursement?"

authz decides who can do what to budgets and reimbursements in Warchest. It stores the permission relations between users and objects and answers questions like "Can Bob approve this reimbursement?"

> **TODO:** 
- nothing in the API uses this package yet so middleware permission checks on the user session tokens have not been made
- creating budgets and archiving rules don't exist yet. Need to create a permission check similar to checkBudget for this


| File | What it holds |
| --- | --- |
| `routes.go` | The functions the rest of the app calls |
| `services.go` | Private functions that talk to SpiceDB |
| `types.go` | ID types, permissions and errors |
| `client.go` | Connecting to SpiceDB and combining and uploading the ambush and warchest schema |
| `spicedb_schema.zed` | The rules for who can do what |
| `testdata/ambush.zed` | A copy of the Ambush schema, used by the tests |

## How to use the authz package

Create a service when the app starts

```go
client, err := authz.BuildClient(
	os.Getenv("SPICEDB_ADDRESS"), os.Getenv("SPICEDB_PRESHARED_KEY"),
)
if err != nil {
	return err
}
az := authz.NewService(client)
```

Check permission before you change anything in Postgres. `nil` means the caller is allowed:
If you are writing new routes in routes.go make sure you always call CheckBudget to prevent any
user from just calling our routes without going through the permission checks

```go
err := az.CheckBudget(ctx, callerID, authz.PermissionManageItems, budgetID)
if errors.Is(err, authz.ErrForbidden) {
	// not allowed: 403 error
}
if err != nil {
	// spicedb failed: 500 error
}
```

callerID must come from the logged-in session, never from the request body. Otherwise anyone can pretend to be someone else.

### ID types

Each ID has its own type, defined in types.go so that IDs passed in the wrong order are caught

```go
type (
    // UserID is the user being affected
	UserID          string
	BudgetID        string
	OrgID           string
	ReimbursementID string
	// CallerID is the logged-in user making the request
	CallerID string
)
```
As soon as they enter the app make sure you convert them to their appropriate types

```go

caller := authz.CallerID(sessionUserID)
reimbursement := authz.ReimbursementID(strconv.FormatInt(id, 10))

```

## Who can do what

People get access to a budget in one of three ways:

- **Member:** added to the budget
- **Manager:** put in charge of the budget. A budget can have several managers
- **Exec:** an exec of the org the budget is linked to. The execs are supplied by ambush 

### Budgets

| Permission | Member | Manager | Exec | Works when archived |
| --- | :-: | :-: | :-: | :-: |
| `PermissionView` | ✓ | ✓ | ✓ | ✓ |
| `PermissionCreateRequest` | ✓ | ✓ | ✓ | |
| `PermissionViewFinances` | | ✓ | ✓ | ✓ |
| `PermissionManageItems` | | ✓ | ✓ | ✓ |
| `PermissionManageMembers` | | ✓ | ✓ | ✓ |
| `PermissionManage` | | ✓ | ✓ | |
| `PermissionManageFinances` (includes changing the amount) | | | ✓ | |
| `PermissionAssignManager` (adding and removing) | | | ✓ | |
| `PermissionArchive` | | | ✓ | |
| `PermissionUnarchive` | | | ✓ | ✓ |

### Reimbursements

| Permission | Who has it | Works when the budget is archived |
| --- | --- | :-: |
| `ReimbursementView` | The requester, managers and execs | ✓ |
| `ReimbursementCancel` | The requester only | ✓ |
| `ReimbursementApprove` | Execs, but never for their own request | |


## Functions in routes.go

| Function | What it does | Permission required |
| --- | --- | --- |
| `CheckBudget` | Checks to see if user has a permission for a budget| |
| `LinkBudgetOrg` | Links a new budget to its org, which gives the org's execs access | Not checked |
| `AddBudgetMember`, `RemoveBudgetMember` | Adds or removes a member | PermissionManageMembers |
| `AddBudgetManager`, `RemoveBudgetManager` | Adds or removes a manager | PermissionAssignManager |
| `ArchiveBudget` | Archives a budget | PermissionArchive |
| `UnarchiveBudget` | Brings a budget back | PermissionUnarchive |
| `ListBudgetMembers`, `ListBudgetManagers` | Lists people added directly, so execs aren't included | PermissionView |
| `ListUsersWithPermission` | Lists everyone who has a permission, including execs | PermissionView |
| `ListBudgetsForUser` | Lists the budgets a user has a permission on | May need to check |
| `CreateReimbursement` | Links a new reimbursement to its budget and makes the caller the requester | PermissionCreateRequest on the budget |
| `CheckReimbursement` | Checks one permission on a reimbursement | |
| `ListReimbursementsForUser` | Lists the reimbursements a user has a permission on | Not checked |
