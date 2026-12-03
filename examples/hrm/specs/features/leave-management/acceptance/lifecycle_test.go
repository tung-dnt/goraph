package acceptance_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/tung-dnt/leanflow/workflow"

	"example.com/hrm/internal/hrm/domain"
	"example.com/hrm/internal/hrm/workflows"
)

// leave is an entity of the lifecycle: the request it carries, and where it is.
type leave struct {
	request  domain.LeaveRequest
	status   workflow.State
	attempts int
}

type tx struct{}

// store keeps leave entities in memory, as M0 asks: persistence is M2.
type store struct {
	mu   sync.Mutex
	rows map[string]leave
}

func (s *store) Load(_ context.Context, id string) (*leave, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.rows[id]
	if !ok {
		return nil, errors.New("not found")
	}
	return &r, nil
}

func (s *store) Insert(_ context.Context, e *leave, commit func(tx) error) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.rows[e.request.ID]; ok {
		return false, nil
	}
	if err := run(commit); err != nil {
		return false, err
	}
	s.rows[e.request.ID] = *e
	return true, nil
}

func (s *store) Transition(_ context.Context, e *leave, from, to workflow.State, commit func(tx) error) (*leave, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.rows[e.request.ID]
	if r.status != from {
		return nil, workflow.ErrConflict
	}
	if err := run(commit); err != nil {
		return nil, err
	}
	r.status, r.attempts = to, e.attempts
	s.rows[e.request.ID] = r
	return &r, nil
}

func (s *store) Claim(_ context.Context, e *leave) (*leave, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.rows[e.request.ID]
	r.attempts++
	s.rows[e.request.ID] = r
	return &r, nil
}

func (*store) Status(e *leave) workflow.State { return e.status }
func (*store) ID(e *leave) string             { return e.request.ID }
func (*store) Attempts(e *leave) int          { return e.attempts }

// run calls a transition's commit; a transition without Commit has none.
func run(commit func(tx) error) error {
	if commit == nil {
		return nil
	}
	return commit(tx{})
}

func lifecycle(t *testing.T) *workflow.Orchestrator[*leave, tx] {
	t.Helper()
	def := workflows.Lifecycle[*leave, tx](func(l *leave) domain.LeaveRequest { return l.request })
	o, err := workflow.New(def, workflow.Entity[*leave, tx](&store{rows: map[string]leave{}}))
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// submit starts a request in draft, submits it, and runs it to the state where it waits or ends.
func submit(t *testing.T, o *workflow.Orchestrator[*leave, tx], id string, days int) workflow.Result {
	t.Helper()
	ctx := context.Background()
	e := &leave{request: domain.LeaveRequest{ID: id, EmployeeID: "e1", RequestedDays: days}, status: workflows.LifecycleDraft}
	if _, err := o.Start(ctx, id, e); err != nil {
		t.Fatal(err)
	}
	if _, err := workflows.LifecycleSubmit(ctx, o.Advance, id, nil); err != nil {
		t.Fatal(err)
	}
	res, err := o.Run(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestLifecycle_SubmittedRequestWaitsThenIsApproved(t *testing.T) {
	o := lifecycle(t)
	if res := submit(t, o, "r1", 3); res.State != workflows.LifecyclePending || res.Outcome != workflow.Idle {
		t.Fatalf("after submit: %+v, want idle in pending", res)
	}
	if _, err := workflows.LifecycleApprove(context.Background(), o.Advance, "r1", nil); err != nil {
		t.Fatal(err)
	}
	res, err := o.Run(context.Background(), "r1")
	if err != nil || res.State != workflows.LifecycleApproved || res.Outcome != workflow.Final {
		t.Fatalf("after approve: %+v, %v; want final in approved", res, err)
	}
}

func TestLifecycle_EmptyRequestIsRejected(t *testing.T) {
	o := lifecycle(t)
	if res := submit(t, o, "r2", 0); res.State != workflows.LifecycleRejected || res.Outcome != workflow.Final {
		t.Fatalf("after submit: %+v, want final in rejected", res)
	}
}
