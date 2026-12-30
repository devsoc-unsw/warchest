package authz

// This file currently tests the following:
// - Ambush and Warchest spicedb schema files are compatible
// - Users, Managers and Execs all have their assigned perms
// - Execs lose access when they leave their role
// - Adding, removing and listing who has access to a budget
// - Archiving blocks certain actions from being performed
// - Reimbursements are correctly handled
// - Users without perms cannot access restricted functions

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	v1 "github.com/authzed/authzed-go/proto/authzed/api/v1"
	"github.com/authzed/authzed-go/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	testOrg     OrgID    = "test_org"
	otherOrg    OrgID    = "other_org"
	snackBudget BudgetID = "test_snacks"
	otherBudget BudgetID = "test_other"
)

// Ambush types, used to set up execs the same way the ambush app does
const (
	typeTeam objectType = "ambush/team"
	typeRole objectType = "ambush/role"
)

// testSchema joins the ambush schema with the warchest schema as spicedb holds the
// org definitions for warchest. An exact copy of the ambush schema has been put into
// testdata, if changes are made to the ambush schema you must change the copy
func testSchema(t *testing.T) string {
	t.Helper()
	ambush, err := os.ReadFile(filepath.Join("testdata", "ambush.zed"))
	must(t, err)
	warchest, err := os.ReadFile("spicedb_schema.zed")
	must(t, err)
	return string(ambush) + "\n" + string(warchest)
}

// clearRelationships deletes everything earlier tests wrote. It has to run before
// the schema is written, because SpiceDB won't remove a relation that is in use.
func clearRelationships(ctx context.Context, t *testing.T, client *authzed.Client) {
	t.Helper()
	for _, kind := range []objectType{
		typeReimbursement, typeBudget, typeOrg, typeTeam, typeRole,
	} {
		_, err := client.DeleteRelationships(ctx, &v1.DeleteRelationshipsRequest{
			RelationshipFilter: &v1.RelationshipFilter{ResourceType: string(kind)},
		})
		// a new SpiceDB has no schema yet, so there is nothing to delete
		if err != nil && status.Code(err) != codes.FailedPrecondition {
			t.Fatal(err)
		}
	}
}

// addExec makes a user an exec of an org. Ambush has to first make a team with the
// exec role (team of execs) and bind the user to that team
func addExec(ctx context.Context, t *testing.T, s *Service, org OrgID, user UserID) {
	t.Helper()
	team, role := execTeam(org), execRole(org)
	must(t, s.writeRelationship(ctx, orgObject(org), "exec_team", team))
	must(t, s.writeRelationship(ctx, team, "org", orgObject(org)))
	must(t, s.writeRelationship(ctx, team, "role", role))
	must(t, s.writeRelationship(ctx, role, "team", team))
	must(t, s.writeRelationship(ctx, role, "holder", userObject(user)))
}

func execTeam(org OrgID) object { return object{typeTeam, string(org) + "_execs"} }
func execRole(org OrgID) object { return object{typeRole, string(org) + "_exec"} }

// newTestService needs a throwaway SpiceDB, because it replaces the whole schema
func newTestService(t *testing.T) (context.Context, *Service) {
	t.Helper()
	addr := os.Getenv("SPICEDB_ADDRESS")
	if addr == "" {
		t.Fatal("SPICEDB_ADDRESS is not set, run this in the dev container")
	}
	client, err := NewInsecureClient(addr, os.Getenv("SPICEDB_PRESHARED_KEY"))
	if err != nil {
		t.Fatalf("connect to SpiceDB: %v", err)
	}
	// Context to prevent blocking calls
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	// Releases resources when the test finishes to avoid waiting on timer
	t.Cleanup(cancel)

	// Start every test with no budgets
	clearRelationships(ctx, t, client)

	path := filepath.Join(t.TempDir(), "schema.zed")
	must(t, os.WriteFile(path, []byte(testSchema(t)), 0o600))
	must(t, WriteSchemaFromFile(ctx, client, path))

	s := NewService(client)
	addExec(ctx, t, s, testOrg, "exec")
	addExec(ctx, t, s, otherOrg, "other_exec")
	must(t, s.LinkBudgetOrg(ctx, snackBudget, testOrg))
	must(t, s.LinkBudgetOrg(ctx, otherBudget, testOrg))
	must(t, s.AddBudgetManager(ctx, "exec", snackBudget, "manager"))
	must(t, s.AddBudgetMember(ctx, "manager", snackBudget, "member"))
	must(t, s.AddBudgetMember(ctx, "exec", otherBudget, "member"))
	return ctx, s
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func assertCheck(
	ctx context.Context, t *testing.T, s *Service,
	caller CallerID, permission BudgetPermission, want bool,
) {
	t.Helper()
	err := s.CheckBudget(ctx, caller, permission, snackBudget)
	if err != nil && !errors.Is(err, ErrForbidden) {
		t.Fatal(err)
	}
	if got := err == nil; got != want {
		t.Errorf("%s has %s = %v, want %v", caller, permission, got, want)
	}
}

func assertIDs[T ~string](t *testing.T, got []T, err error, want ...T) {
	t.Helper()
	must(t, err)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func assertForbidden(t *testing.T, action string, err error) {
	t.Helper()
	if !errors.Is(err, ErrForbidden) {
		t.Errorf("%s: got error %v, want ErrForbidden", action, err)
	}
}

func TestPermissions(t *testing.T) {
	ctx, s := newTestService(t)
	memberCan := []BudgetPermission{
		PermissionView, PermissionCreateRequest,
	}
	managerCan := append([]BudgetPermission{
		PermissionViewFinances, PermissionManage, PermissionManageItems,
		PermissionManageMembers,
	}, memberCan...)
	execCan := []BudgetPermission{
		PermissionView, PermissionCreateRequest, PermissionViewFinances,
		PermissionManage, PermissionManageItems, PermissionManageFinances,
		PermissionManageMembers,
		PermissionAssignManager,
		PermissionArchive, PermissionUnarchive,
	}

	allowed := map[CallerID][]BudgetPermission{
		"stranger": {}, "other_exec": {},
		"member": memberCan, "manager": managerCan, "exec": execCan,
	}
	for user, permissions := range allowed {
		for _, p := range execCan {
			assertCheck(ctx, t, s, user, p, slices.Contains(permissions, p))
		}
	}
}

func TestArchive(t *testing.T) {
	ctx, s := newTestService(t)

	must(t, s.ArchiveBudget(ctx, "exec", snackBudget))
	assertCheck(ctx, t, s, "exec", PermissionManageFinances, false)
	assertCheck(ctx, t, s, "member", PermissionCreateRequest, false)
	assertCheck(ctx, t, s, "member", PermissionView, true)
	managers, err := s.ListUsersWithPermission(
		ctx, "member", snackBudget, PermissionManage,
	)
	assertIDs(t, managers, err)

	must(t, s.UnarchiveBudget(ctx, "exec", snackBudget))
	assertCheck(ctx, t, s, "exec", PermissionManageFinances, true)
}

// Execs come from ambush, so changes there have to change access here
func TestExecsFollowAmbush(t *testing.T) {
	archive := func(o object) func(context.Context, *Service) error {
		return func(ctx context.Context, s *Service) error {
			return s.writeRelationship(ctx, o, "archived", userObject(everyone))
		}
	}
	changes := map[string]func(context.Context, *Service) error{
		"exec leaves role": func(ctx context.Context, s *Service) error {
			return s.deleteRelationship(
				ctx, execRole(testOrg), "holder", userObject("exec"),
			)
		},
		"role archived": archive(execRole(testOrg)),
		"team archived": archive(execTeam(testOrg)),
		"org archived":  archive(orgObject(testOrg)),
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			ctx, s := newTestService(t)
			must(t, s.CreateReimbursement(ctx, "member", "r1", snackBudget))
			assertCheck(ctx, t, s, "exec", PermissionManageFinances, true)

			must(t, change(ctx, s))
			assertCheck(ctx, t, s, "exec", PermissionManageFinances, false)
			assertCheck(ctx, t, s, "exec", PermissionView, false)
			assertReimbursement(ctx, t, s, "r1", "exec")
			// People added to the budget itself keep their access
			assertCheck(ctx, t, s, "manager", PermissionManage, true)
		})
	}
}

func TestLists(t *testing.T) {
	ctx, s := newTestService(t)

	members, err := s.ListBudgetMembers(ctx, "member", snackBudget)
	assertIDs(t, members, err, "member")
	managers, err := s.ListBudgetManagers(ctx, "member", snackBudget)
	assertIDs(t, managers, err, "manager")
	budgets, err := s.ListBudgetsForUser(ctx, "member", PermissionView)
	assertIDs(t, budgets, err, snackBudget, otherBudget)
	viewers, err := s.ListUsersWithPermission(
		ctx, "member", snackBudget, PermissionView,
	)
	assertIDs(t, viewers, err, "exec", "manager", "member")
}

func TestRemove(t *testing.T) {
	ctx, s := newTestService(t)

	must(t, s.RemoveBudgetMember(ctx, "manager", snackBudget, "member"))
	assertCheck(ctx, t, s, "member", PermissionView, false)
	must(t, s.RemoveBudgetManager(ctx, "exec", snackBudget, "manager"))
	assertCheck(ctx, t, s, "manager", PermissionView, false)
}

func TestForbiddenCallers(t *testing.T) {
	ctx, s := newTestService(t)

	assertForbidden(t, "member adds member",
		s.AddBudgetMember(ctx, "member", snackBudget, "friend"))
	assertForbidden(t, "member removes member",
		s.RemoveBudgetMember(ctx, "member", snackBudget, "member"))
	assertForbidden(t, "manager adds manager",
		s.AddBudgetManager(ctx, "manager", snackBudget, "friend"))
	assertForbidden(t, "manager removes manager",
		s.RemoveBudgetManager(ctx, "manager", snackBudget, "manager"))
	assertForbidden(t, "manager archives",
		s.ArchiveBudget(ctx, "manager", snackBudget))
	assertForbidden(t, "manager unarchives",
		s.UnarchiveBudget(ctx, "manager", snackBudget))

	_, err := s.ListBudgetMembers(ctx, "stranger", snackBudget)
	assertForbidden(t, "stranger lists members", err)
	_, err = s.ListBudgetManagers(ctx, "stranger", snackBudget)
	assertForbidden(t, "stranger lists managers", err)
	_, err = s.ListUsersWithPermission(
		ctx, "stranger", snackBudget, PermissionView,
	)
	assertForbidden(t, "stranger lists viewers", err)

	// Nothing above should have changed who has access
	assertCheck(ctx, t, s, "friend", PermissionView, false)
	assertCheck(ctx, t, s, "member", PermissionView, true)
	assertCheck(ctx, t, s, "manager", PermissionManage, true)
}

func TestEmptyIDs(t *testing.T) {
	ctx, s := newTestService(t)

	if err := s.AddBudgetMember(ctx, "exec", snackBudget, ""); err == nil {
		t.Error("adding a member with an empty ID should fail")
	}
	if err := s.AddBudgetMember(ctx, "", snackBudget, "friend"); err == nil {
		t.Error("an empty caller should fail")
	}
	if _, err := s.ListBudgetMembers(ctx, "exec", ""); err == nil {
		t.Error("listing members of an empty budget ID should fail")
	}
}

func assertReimbursement(
	ctx context.Context, t *testing.T, s *Service, id ReimbursementID,
	caller CallerID, want ...ReimbursementPermission,
) {
	t.Helper()
	for _, p := range []ReimbursementPermission{
		ReimbursementView, ReimbursementCancel, ReimbursementApprove,
	} {
		err := s.CheckReimbursement(ctx, caller, p, id)
		if err != nil && !errors.Is(err, ErrForbidden) {
			t.Fatal(err)
		}
		if got := err == nil; got != slices.Contains(want, p) {
			t.Errorf("%s has %s on %s = %v", caller, p, id, got)
		}
	}
}

func TestReimbursementPermissions(t *testing.T) {
	ctx, s := newTestService(t)
	must(t, s.AddBudgetMember(ctx, "exec", snackBudget, "friend"))
	must(t, s.CreateReimbursement(ctx, "member", "r1", snackBudget))

	assertReimbursement(ctx, t, s, "r1", "stranger")
	assertReimbursement(ctx, t, s, "r1", "friend")
	assertReimbursement(ctx, t, s, "r1", "other_exec")
	assertReimbursement(
		ctx, t, s, "r1", "member", ReimbursementView, ReimbursementCancel,
	)
	assertReimbursement(ctx, t, s, "r1", "manager", ReimbursementView)
	assertReimbursement(
		ctx, t, s, "r1", "exec", ReimbursementView, ReimbursementApprove,
	)

	// Requests on an archived budget can be viewed but not approved
	must(t, s.ArchiveBudget(ctx, "exec", snackBudget))
	assertReimbursement(ctx, t, s, "r1", "exec", ReimbursementView)
	assertReimbursement(ctx, t, s, "r1", "manager", ReimbursementView)
	assertForbidden(t, "request on archived budget",
		s.CreateReimbursement(ctx, "member", "r2", snackBudget))
}

func TestExecCannotApproveOwnReimbursement(t *testing.T) {
	ctx, s := newTestService(t)
	must(t, s.AddBudgetMember(ctx, "exec", snackBudget, "exec"))
	must(t, s.CreateReimbursement(ctx, "exec", "r1", snackBudget))

	assertReimbursement(
		ctx, t, s, "r1", "exec", ReimbursementView, ReimbursementCancel,
	)
}

func TestCreateReimbursement(t *testing.T) {
	ctx, s := newTestService(t)

	assertForbidden(t, "stranger creates request",
		s.CreateReimbursement(ctx, "stranger", "r1", snackBudget))
	must(t, s.CreateReimbursement(ctx, "manager", "r1", snackBudget))

	// A second user can't take over the request or move it to another budget
	err := s.CreateReimbursement(ctx, "member", "r1", otherBudget)
	if !errors.Is(err, ErrAlreadyExists) {
		t.Errorf("reusing an ID: got error %v, want ErrAlreadyExists", err)
	}
	assertReimbursement(ctx, t, s, "r1", "member")

	if err := s.CreateReimbursement(ctx, "member", "", snackBudget); err == nil {
		t.Error("an empty reimbursement ID should fail")
	}
}

func TestListReimbursementsForUser(t *testing.T) {
	ctx, s := newTestService(t)
	must(t, s.CreateReimbursement(ctx, "member", "r1", snackBudget))
	must(t, s.CreateReimbursement(ctx, "manager", "r2", snackBudget))
	must(t, s.CreateReimbursement(ctx, "member", "r3", otherBudget))

	ids, err := s.ListReimbursementsForUser(ctx, "member", ReimbursementView)
	assertIDs(t, ids, err, "r1", "r3")
	ids, err = s.ListReimbursementsForUser(ctx, "manager", ReimbursementView)
	assertIDs(t, ids, err, "r1", "r2")
	ids, err = s.ListReimbursementsForUser(ctx, "exec", ReimbursementApprove)
	assertIDs(t, ids, err, "r1", "r2", "r3")
}
