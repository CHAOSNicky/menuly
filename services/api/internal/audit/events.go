package audit

// definitions lists every registered event. Schemas are closed objects:
// a field that is not declared here cannot reach the audit log (doc 09 §4.1).
var definitions = []Definition{
	{
		// doc 09 §4.10, F4: one event per deploy. deployed_by is a source
		// label; GitHub's deployment history records who approved.
		Name: "release.deployed", Class: ClassAudit, Platform: true, Version: 1,
		Schema: `{
  "type": "object",
  "additionalProperties": false,
  "required": ["git_sha", "environment", "migration_version", "deployed_by"],
  "properties": {
    "git_sha": {"type": "string", "pattern": "^[0-9a-f]{40}$"},
    "environment": {"enum": ["local", "test", "production"]},
    "migration_version": {"type": "integer", "minimum": 0},
    "deployed_by": {"enum": ["deploy-workflow", "instance-rebuild"]}
  }
}`,
	},
	{
		// doc 09 §4.10: class B, logged by the job error handler.
		Name: "job.failed", Class: ClassLog, Version: 1,
		Schema: jobEventSchema,
	},
	{
		Name: "job.discarded", Class: ClassLog, Version: 1,
		Schema: jobEventSchema,
	},
}

// jobEventSchema is the payload of job.failed and job.discarded. The job's
// arguments are never part of it: they may hold identifiers only, and the
// error text may hold personal data.
const jobEventSchema = `{
  "type": "object",
  "additionalProperties": false,
  "required": ["kind", "attempt", "error_code"],
  "properties": {
    "kind": {"type": "string", "maxLength": 100},
    "attempt": {"type": "integer", "minimum": 1},
    "error_code": {"type": "string", "maxLength": 100},
    "restaurant_id": {"type": ["string", "null"], "format": "uuid"}
  }
}`
