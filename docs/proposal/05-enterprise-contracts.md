# 05 — Enterprise contracts, connectors and operations

Services expose versioned capabilities. A feature can consume several services; data has one explicit owner. Generate provider adapters and typed consumer clients from the same contract. Use OpenAPI for REST, AsyncAPI/JSON Schema for events, Protobuf where RPC is needed, CloudEvents envelopes and Pact where consumer-driven tests add value. Reuse compatibility tools such as oasdiff and Buf; do not invent another wire protocol.

```yaml
id: patient.get-contact-preferences
version: 1.0.0
owner: patient-service
kind: query
transport: {type: http, method: GET, path: '/patients/{patientId}/preferences'}
input: {patientId: uuid}
output: {consentGranted: boolean, preferredChannel: string}
errors: [PatientNotFound, AccessDenied]
policy: {permission: patient.contact.read, timeout: 3s}
```

Consumers pin versions and declare dependencies. CI checks compatibility against released contracts and known consumers, including behavioral compatibility where schema checks cannot suffice. Breaking changes require explicit versioning and rollout plans: provider supports both versions, consumers migrate, usage is observed, then old version retires. A single Git commit does not imply atomic production deployment.

## Communication and connectors

Declare sync query, async command, event, durable workflow or batch/stream explicitly. Generate serialization, identity, timeout/deadline, trace propagation and error mapping. Retry only safe/idempotent operations, with bounded attempts and backoff; handle rate limits, dead letters and reconciliation. Circuit breaking is optional and deployment-aware. External calls are not part of local DB atomicity; use outbox and compensation where appropriate.

```yaml
id: notifications.sms
provider: twilio
operations:
  send:
    input: SendSMSInput
    output: SendSMSResult
    timeout: 10s
    idempotency: required
secrets: [TWILIO_ACCOUNT_SID, TWILIO_AUTH_TOKEN]
```

Connector contracts and wiring are generated; provider implementations are separately scoped. Reuse approved SDKs for DynamoDB, S3, Redis, SQS, EventBridge, FHIR, OIDC and external services. Validate actual provider idempotency support; never assume a declared policy guarantees it. Secrets are references only, not graph values.

## Operational intelligence

Attach stable service, feature, operation, workflow, step and contract IDs to OpenTelemetry traces and logs. Use existing telemetry storage (CloudWatch/Grafana etc.). Redact sensitive patient data; avoid high-cardinality identifiers in metrics. Track deployed contract versions and actual telemetry separately from static graph. Overlay observed failures and impacted features, not invented live status. Runtime observations provide evidence for sampled executions, not universal correctness. Defer operational dashboard until compiler and CI are proven.
