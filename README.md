# Policy Surrender System - Go Implementation

This repository contains Go implementations of a policy surrender workflow based on two Mermaid flow diagrams:
1. **Regular Flow** - Traditional synchronous processing
2. **Temporal Flow** - Temporal.io workflow-based asynchronous processing

## Overview

The policy surrender process handles the complete lifecycle of surrendering an insurance policy, including:
- Eligibility verification
- Surrender value calculation
- Assignment handling (absolute/conditional)
- Loan deductions
- Approval workflows
- Customer consent
- Payment disbursement

## Project Structure

```
surrender/
├── models/
│   └── types.go                    # Domain models and data structures
├── regularflow/
│   └── surrender_service.go        # Regular flow implementation
├── temporalflow/
│   ├── workflow.go                 # Temporal workflow definition
│   ├── activities.go               # Temporal activities implementation
│   ├── signals.go                  # Signal definitions
│   ├── worker.go                   # Worker setup
│   └── client.go                   # Client for workflow interaction
├── examples/
│   ├── regular_flow_example.go     # Usage example for regular flow
│   └── temporal_flow_example.go    # Usage example for Temporal flow
├── regularflow.mmd                 # Regular flow Mermaid diagram
├── temporalflow.mmd                # Temporal flow Mermaid diagram
├── go.mod                          # Go module definition
└── README.md                       # This file
```

## Key Features

### Regular Flow (`regularflow/`)

The regular flow implements a synchronous, procedural approach:

- **Direct Function Calls**: Each step is executed sequentially
- **Simple Error Handling**: Returns errors immediately
- **Stateless Processing**: No built-in state management
- **Synchronous Approval**: Assumes approval/consent is available

**Key Components:**
- `SurrenderService`: Main service orchestrating the flow
- `PolicyRepository`: Policy data access interface
- `CalculationService`: Surrender value calculations
- `DisbursementService`: Payment processing

### Temporal Flow (`temporalflow/`)

The Temporal flow implements an asynchronous, event-driven approach:

- **Activities**: Individual units of work with automatic retries
- **Signals**: External events (approvals, data submissions)
- **State Management**: Temporal maintains workflow state
- **Async Processing**: Wait for external inputs without blocking
- **Fault Tolerance**: Automatic retries and recovery

**Key Components:**
- `SurrenderWorkflow`: Main workflow orchestration
- `SurrenderActivities`: Activity implementations
- **Signals**:
  - `IndexerSubmitted`: Indexer completes data entry
  - `DESubmitted`: Data entry submitted
  - `QCSubmitted`: QC submitted
  - `ApproverDecision`: Approval decision
  - `CustomerConsent`: Customer consent received

## Flow Comparison

| Aspect | Regular Flow | Temporal Flow |
|--------|--------------|---------------|
| Execution | Synchronous | Asynchronous |
| State Management | Manual | Automatic |
| Retries | Manual | Built-in |
| Human Tasks | Blocking | Signal-based |
| Fault Tolerance | Limited | Robust |
| Scalability | Vertical | Horizontal |
| Complexity | Lower | Higher |

## Surrender Process Steps

### 1. Eligibility Checks
- Policy age ≥ 3 years
- Product eligible for surrender
- Valid policy status
- No pending death claims
- Not in auto-surrender

### 2. Policy Status Validation
- Only AP (Active Premium) or AN (Active Non-Premium) allowed
- Lapsed policies must be revived first

### 3. Surrender Value Calculation
- **Paid-Up Value**: Based on premiums paid
- **Revisionary Bonus**: If policy term ≥ 5 years
- **Surrender Factor**: Age-based factor
- **Special Factors**: Equivalent age factor for Young Star policies

### 4. Assignment Handling
- **Absolute**: Equal split among assignees
- **Conditional**: Consideration to assignees, balance to insured
- **None**: Full amount to policy holder

### 5. Loan Deduction
- Deduct outstanding loan amount
- Deduct accrued interest

### 6. Approval & Consent
- Approver reviews and approves
- Customer provides consent

### 7. Disbursement
- Stop premium recovery
- Update paid-to-date
- Generate sanction order
- Process payment
- Update policy status to TR (Terminated - Surrender)

## Installation

```bash
# Clone the repository
git clone <repository-url>
cd surrender

# Install dependencies
go mod download

# For Temporal flow, ensure Temporal server is running
# Using Docker:
docker run -p 7233:7233 temporalio/auto-setup:latest
```

## Usage

### Regular Flow Example

```go
package main

import (
    "surrender/examples"
)

func main() {
    examples.RunRegularFlowExample()
}
```

### Temporal Flow Example

```go
package main

import (
    "surrender/examples"
)

func main() {
    // Start worker in a separate process/goroutine
    go examples.RunTemporalWorkerExample()

    // Execute workflow with signals
    examples.RunTemporalFlowExample()
}
```

## Temporal Workflow Signal Flow

```
1. Start Workflow → Policy Fetch → Eligibility Check
2. Wait for IndexerSubmitted Signal → Save Indexing Data
3. Wait for DESubmitted Signal → Validate DE Data
   └─→ If invalid: Send DE_ReworkRequested → Loop to step 3
4. Wait for QCSubmitted Signal → Validate QC Data
   └─→ If invalid: Send QC_ReworkRequested → Loop to step 3
5. Calculate Surrender Quote → Handle Assignment → Deduct Loan
6. Wait for ApproverDecision Signal
   └─→ If rejected: Fail Workflow
7. Wait for CustomerConsent Signal
   └─→ If no consent: Cancel Surrender
8. Pre-Disbursement → Payment Processing → Update Policy
9. Complete Workflow
```

## API Interfaces

### Policy Repository
```go
type PolicyRepository interface {
    GetPolicy(policyNumber string) (*models.Policy, error)
    UpdatePolicyStatus(policyNumber string, status models.PolicyStatus) error
    UpdatePaidToDate(policyNumber string, date time.Time) error
}
```

### Calculation Service
```go
type CalculationService interface {
    CalculateSurrenderFactor(policy *models.Policy) (float64, error)
    CalculateEquivalentAgeFactor(policy *models.Policy) (float64, error)
}
```

### Disbursement Service
```go
type DisbursementService interface {
    ProcessPayment(payload *models.DisbursementPayload) error
    GenerateSanctionOrder(quote *models.SurrenderQuote) (string, error)
}
```

## Data Models

### Policy
- Policy details (number, status, type, product)
- Dates (issue, paid-to-date)
- Financial info (sum assured, premiums)
- Assignment details
- Loan information

### Surrender Quote
- Paid-up value
- Bonuses
- Surrender factors
- Deductions
- Net payable amount
- Assignment split

### Workflow States
- Indexing Data
- Data Entry Data
- QC Data
- Approval Status
- Consent Status

## Error Handling

### Regular Flow
- Returns errors immediately
- Caller responsible for retry logic
- No automatic state recovery

### Temporal Flow
- Automatic activity retries
- Configurable retry policies
- State persisted across failures
- Manual intervention marking for critical failures

## Testing

```bash
# Run tests for regular flow
go test ./regularflow/... -v

# Run tests for Temporal flow
go test ./temporalflow/... -v

# Run integration tests
go test ./... -v -tags=integration
```

## Configuration

### Temporal Settings

```go
// Activity options
activityOptions := workflow.ActivityOptions{
    StartToCloseTimeout: 10 * time.Minute,
    RetryPolicy: &workflow.RetryPolicy{
        MaximumAttempts: 3,
    },
}

// Workflow options
workflowOptions := client.StartWorkflowOptions{
    ID:        "surrender-<policy-number>",
    TaskQueue: "surrender-task-queue",
}
```

## Production Considerations

1. **Database Integration**: Implement actual repository interfaces
2. **External Services**: Integrate with real calculation and disbursement systems
3. **Security**: Add authentication and authorization
4. **Logging**: Implement structured logging
5. **Monitoring**: Add metrics and tracing
6. **Validation**: Enhanced input validation
7. **Idempotency**: Ensure payment operations are idempotent
8. **Auditing**: Track all state changes and decisions

## When to Use Each Approach

### Use Regular Flow When:
- Simple, synchronous processes
- Low volume, low concurrency
- No long-running human tasks
- Minimal state management needed
- Quick development time critical

### Use Temporal Flow When:
- Complex, multi-step processes
- Human-in-the-loop workflows
- Long-running processes
- Need for fault tolerance
- Scale and reliability critical
- Async event-driven architecture

## License

[Add your license here]

## Contributing

[Add contribution guidelines here]
