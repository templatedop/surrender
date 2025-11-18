package temporalflow

import (
	"errors"
	"fmt"
	"time"

	"go.temporal.io/sdk/workflow"

	"surrender/models"
)

// SurrenderWorkflow implements the Temporal workflow for policy surrender
func SurrenderWorkflow(ctx workflow.Context, policyNumber string) (*models.SurrenderOutcome, error) {
	logger := workflow.GetLogger(ctx)
	logger.Info("SurrenderWorkflow started", "PolicyNumber", policyNumber)

	// Setup activity options
	activityOptions := workflow.ActivityOptions{
		StartToCloseTimeout: 10 * time.Minute,
		RetryPolicy: &workflow.RetryPolicy{
			MaximumAttempts: 3,
		},
	}
	ctx = workflow.WithActivityOptions(ctx, activityOptions)

	var activities *SurrenderActivities
	var policy *models.Policy
	var quote *models.SurrenderQuote

	// ========== FETCH POLICY SUMMARY ==========
	err := workflow.ExecuteActivity(ctx, activities.FetchPolicySummary, policyNumber).Get(ctx, &policy)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch policy summary: %w", err)
	}

	// ========== ELIGIBILITY CHECKS ==========
	var eligibility *models.EligibilityResult
	err = workflow.ExecuteActivity(ctx, activities.CheckEligibility, policy).Get(ctx, &eligibility)
	if err != nil {
		return nil, fmt.Errorf("eligibility check failed: %w", err)
	}

	if !eligibility.Eligible {
		return &models.SurrenderOutcome{
			Success:      false,
			ErrorMessage: eligibility.RejectReason,
		}, nil
	}

	// ========== WAIT FOR INDEXER SUBMISSION ==========
	var indexingData models.IndexingData
	signalChan := workflow.GetSignalChannel(ctx, SignalIndexerSubmitted)
	signalChan.Receive(ctx, &indexingData)
	logger.Info("Received IndexerSubmitted signal")

	// Save indexing data
	err = workflow.ExecuteActivity(ctx, activities.SaveIndexingData, policyNumber, indexingData).Get(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to save indexing data: %w", err)
	}

	// ========== WAIT FOR DATA ENTRY (DE) WITH REWORK LOOP ==========
	deApproved := false
	for !deApproved {
		var deData models.DataEntryData
		signalChan = workflow.GetSignalChannel(ctx, SignalDESubmitted)
		signalChan.Receive(ctx, &deData)
		logger.Info("Received DESubmitted signal")

		// Validate DE data
		var deValid bool
		err = workflow.ExecuteActivity(ctx, activities.ValidateDEData, deData).Get(ctx, &deValid)
		if err != nil {
			return nil, fmt.Errorf("DE validation failed: %w", err)
		}

		if !deValid {
			// Send rework signal
			workflow.SignalExternalWorkflow(ctx, workflow.GetInfo(ctx).WorkflowExecution.ID, "",
				SignalDEReworkRequested, "DE data validation failed")
			logger.Info("DE rework requested")
		} else {
			deApproved = true
		}
	}

	// ========== WAIT FOR QC WITH REWORK LOOP ==========
	qcApproved := false
	for !qcApproved {
		var qcData models.QCData
		signalChan = workflow.GetSignalChannel(ctx, SignalQCSubmitted)
		signalChan.Receive(ctx, &qcData)
		logger.Info("Received QCSubmitted signal")

		// Validate QC data
		var qcValid bool
		err = workflow.ExecuteActivity(ctx, activities.ValidateQCData, qcData).Get(ctx, &qcValid)
		if err != nil {
			return nil, fmt.Errorf("QC validation failed: %w", err)
		}

		if !qcValid {
			// Send rework signal back to DE
			workflow.SignalExternalWorkflow(ctx, workflow.GetInfo(ctx).WorkflowExecution.ID, "",
				SignalQCReworkRequested, "QC validation failed")
			logger.Info("QC rework requested, going back to DE")
		} else {
			qcApproved = true
		}
	}

	// ========== SYSTEM SURRENDER QUOTE CALCULATION ==========
	err = workflow.ExecuteActivity(ctx, activities.FetchSurrenderQuote, policy).Get(ctx, &quote)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch surrender quote: %w", err)
	}

	// Compute paid-up, bonus, and factor
	err = workflow.ExecuteActivity(ctx, activities.ComputePaidUpBonusAndFactor, policy, quote).Get(ctx, &quote)
	if err != nil {
		return nil, fmt.Errorf("failed to compute surrender components: %w", err)
	}

	// ========== ASSIGNMENT HANDLING ==========
	switch policy.AssignmentType {
	case models.AssignmentTypeAbsolute:
		err = workflow.ExecuteActivity(ctx, activities.ComputeEqualSplitForAssignees, policy, quote).Get(ctx, &quote)
	case models.AssignmentTypeConditional:
		err = workflow.ExecuteActivity(ctx, activities.ComputeConsiderationDeduction, policy, quote).Get(ctx, &quote)
	case models.AssignmentTypeNone:
		// No assignment changes needed
		logger.Info("No assignment, proceeding")
	}
	if err != nil {
		return nil, fmt.Errorf("assignment handling failed: %w", err)
	}

	// ========== LOAN DEDUCTION ==========
	if policy.LoanOutstanding > 0 {
		err = workflow.ExecuteActivity(ctx, activities.DeductLoanAndInterest, policy, quote).Get(ctx, &quote)
		if err != nil {
			return nil, fmt.Errorf("loan deduction failed: %w", err)
		}
	}

	// ========== COMPUTE NET PAYABLE AMOUNT ==========
	err = workflow.ExecuteActivity(ctx, activities.ComputeNetPayableAmount, quote).Get(ctx, &quote)
	if err != nil {
		return nil, fmt.Errorf("failed to compute net payable: %w", err)
	}

	// ========== WAIT FOR APPROVER DECISION ==========
	var approvalStatus models.ApprovalStatus
	signalChan = workflow.GetSignalChannel(ctx, SignalApproverDecision)
	signalChan.Receive(ctx, &approvalStatus)
	logger.Info("Received ApproverDecision signal", "Approved", approvalStatus.Approved)

	if !approvalStatus.Approved {
		return &models.SurrenderOutcome{
			Success:      false,
			ErrorMessage: "Request rejected by approver: " + approvalStatus.Remarks,
		}, nil
	}

	// ========== WAIT FOR CUSTOMER CONSENT ==========
	var consentStatus models.ConsentStatus
	signalChan = workflow.GetSignalChannel(ctx, SignalCustomerConsent)
	signalChan.Receive(ctx, &consentStatus)
	logger.Info("Received CustomerConsent signal", "ConsentGiven", consentStatus.ConsentGiven)

	if !consentStatus.ConsentGiven {
		return &models.SurrenderOutcome{
			Success:      false,
			ErrorMessage: "Customer consent not received, surrender cancelled",
		}, nil
	}

	// ========== PRE-DISBURSEMENT PROCESS ==========
	err = workflow.ExecuteActivity(ctx, activities.StopPremiumRecovery, policyNumber).Get(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to stop premium recovery: %w", err)
	}

	err = workflow.ExecuteActivity(ctx, activities.UpdatePaidToDateToMonthEnd, policyNumber).Get(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to update paid to date: %w", err)
	}

	// ========== DISBURSEMENT ==========
	var disbursementPayload *models.DisbursementPayload
	err = workflow.ExecuteActivity(ctx, activities.PrepareDisbursementPayload, policy, quote).Get(ctx, &disbursementPayload)
	if err != nil {
		return nil, fmt.Errorf("failed to prepare disbursement payload: %w", err)
	}

	// Trigger disbursement with retry logic
	var paymentSuccess bool
	retryPolicy := &workflow.RetryPolicy{
		InitialInterval:    time.Second,
		BackoffCoefficient: 2.0,
		MaximumInterval:    time.Minute,
		MaximumAttempts:    5,
	}
	activityOptionsWithRetry := workflow.ActivityOptions{
		StartToCloseTimeout: 10 * time.Minute,
		RetryPolicy:         retryPolicy,
	}
	ctxWithRetry := workflow.WithActivityOptions(ctx, activityOptionsWithRetry)

	err = workflow.ExecuteActivity(ctxWithRetry, activities.TriggerDisbursementAPI, disbursementPayload).Get(ctxWithRetry, &paymentSuccess)
	if err != nil || !paymentSuccess {
		// Mark for manual intervention
		workflow.ExecuteActivity(ctx, activities.MarkForManualIntervention, policyNumber, "Disbursement failed").Get(ctx, nil)
		return nil, fmt.Errorf("payment processing failed: %w", err)
	}

	// ========== UPDATE POLICY STATUS ==========
	err = workflow.ExecuteActivity(ctx, activities.UpdatePolicyStatusPaid, policyNumber).Get(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to update policy status: %w", err)
	}

	// ========== END WORKFLOW ==========
	logger.Info("SurrenderWorkflow completed successfully")
	return &models.SurrenderOutcome{
		Success:          true,
		PaymentCompleted: true,
		CompletedAt:      time.Now(),
	}, nil
}
