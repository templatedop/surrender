package temporalflow

import (
	"context"
	"fmt"

	"go.temporal.io/sdk/client"

	"surrender/models"
)

// SurrenderClient wraps Temporal client for surrender operations
type SurrenderClient struct {
	client client.Client
}

// NewSurrenderClient creates a new surrender client
func NewSurrenderClient(temporalClient client.Client) *SurrenderClient {
	return &SurrenderClient{
		client: temporalClient,
	}
}

// StartSurrenderWorkflow initiates a new surrender workflow
func (c *SurrenderClient) StartSurrenderWorkflow(ctx context.Context, policyNumber string) (client.WorkflowRun, error) {
	workflowOptions := client.StartWorkflowOptions{
		ID:        fmt.Sprintf("surrender-%s", policyNumber),
		TaskQueue: "surrender-task-queue",
	}

	we, err := c.client.ExecuteWorkflow(ctx, workflowOptions, SurrenderWorkflow, policyNumber)
	if err != nil {
		return nil, fmt.Errorf("failed to start workflow: %w", err)
	}

	fmt.Printf("Started workflow: WorkflowID=%s, RunID=%s\n", we.GetID(), we.GetRunID())
	return we, nil
}

// SendIndexerSubmitted sends indexer submission signal
func (c *SurrenderClient) SendIndexerSubmitted(ctx context.Context, workflowID string, data models.IndexingData) error {
	return c.client.SignalWorkflow(ctx, workflowID, "", SignalIndexerSubmitted, data)
}

// SendDESubmitted sends data entry submission signal
func (c *SurrenderClient) SendDESubmitted(ctx context.Context, workflowID string, data models.DataEntryData) error {
	return c.client.SignalWorkflow(ctx, workflowID, "", SignalDESubmitted, data)
}

// SendQCSubmitted sends QC submission signal
func (c *SurrenderClient) SendQCSubmitted(ctx context.Context, workflowID string, data models.QCData) error {
	return c.client.SignalWorkflow(ctx, workflowID, "", SignalQCSubmitted, data)
}

// SendApproverDecision sends approver decision signal
func (c *SurrenderClient) SendApproverDecision(ctx context.Context, workflowID string, status models.ApprovalStatus) error {
	return c.client.SignalWorkflow(ctx, workflowID, "", SignalApproverDecision, status)
}

// SendCustomerConsent sends customer consent signal
func (c *SurrenderClient) SendCustomerConsent(ctx context.Context, workflowID string, status models.ConsentStatus) error {
	return c.client.SignalWorkflow(ctx, workflowID, "", SignalCustomerConsent, status)
}

// GetWorkflowResult waits for workflow completion and returns result
func (c *SurrenderClient) GetWorkflowResult(ctx context.Context, workflowRun client.WorkflowRun) (*models.SurrenderOutcome, error) {
	var outcome models.SurrenderOutcome
	err := workflowRun.Get(ctx, &outcome)
	if err != nil {
		return nil, fmt.Errorf("workflow failed: %w", err)
	}
	return &outcome, nil
}

// QueryWorkflowStatus queries the current workflow state
func (c *SurrenderClient) QueryWorkflowStatus(ctx context.Context, workflowID string) (string, error) {
	resp, err := c.client.QueryWorkflow(ctx, workflowID, "", "getStatus")
	if err != nil {
		return "", fmt.Errorf("failed to query workflow: %w", err)
	}

	var status string
	if err := resp.Get(&status); err != nil {
		return "", fmt.Errorf("failed to decode query result: %w", err)
	}

	return status, nil
}
