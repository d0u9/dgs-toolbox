# Vault credential handoff implementation plan

Status: design reviewed. The runtime prototype and implementation are pending.
The first consumer is a local container launcher maintained outside dgs. The vault is the source of credential values. A private profile
names the requested vault entries, intended tool and account, and approved
runtime destination. The profile stores references and settings. Each invocation
reads current values and grants them to one command or explicitly selected shell.
Use invented data in examples, tests, and build logs.

## Before implementation

Use synthetic credentials to prove the runtime path before building the
integration. Keep a no-TTY exec stream open after sending a complete message
and verify the container can start a command while that stream is still open.
Exercise both piped input and an attached terminal on the intended workstation
runtime. Kill the launcher and verify the container exits within the prototype's
configured deadline. Record the tested runtime versions and measured behavior
before enabling credential injection on them. Record the engine and client
versions, host OS and architecture, whether piped input and a TTY both worked,
and the configured and observed time from launcher death to container exit.
Verify expiry with the relay still alive. A runtime with an unverified
transport or exit bound is outside the initial supported set.

## 1. Resolve and deliver vault entries

- Add a generic credentials CLI action for a caller to request one or more
  entries and receive them on an explicitly inherited pipe. Keep the request
  format and entry resolver in the credentials domain. Keep service fields,
  container configuration, and process launching in the external consumer.
- Identify each entry by a vault-relative ciphertext path and, for an archive,
  an exact member path. Use a root-constrained open on the file actually read.
  Refuse special files without blocking, ambiguous normalized member names, and
  unsafe archive entries. Reuse the existing decryption, archive bounds, and
  identity logic. The configured vault and its writers are trusted. Successful age
  decryption of a recipient-encrypted file does not establish who supplied it.
- Open each referenced ciphertext once per request. Keep values that rotate
  together in one source record. Validate all selections before exposing any
  secret bytes. Bound the number of files and entries, the total decoded and
  expanded bytes across the request, and the response size. Hold decrypted
  values in `[]byte`, never `string`, and zero those buffers when the
  handoff ends. This is best effort: Go may already have copied them, so
  the guarantee is only that dgs keeps no reference.
- Prompt on the controlling terminal when interactive unlock is required.
  Fail promptly when the request cannot be unlocked without a terminal.
  Require a caller-created anonymous pipe for the response. Use one bounded,
  versioned message with explicit lengths. Keep secret bytes out of arguments,
  terminal output, and diagnostics. The launcher accepts the batch only after
  reading the complete message and observing successful dgs exit. The vault
  workspace can offer the same operation later through a confirmed Action.

## 2. Prepare and run the consumer

- Resolve a profile from trusted user configuration outside the working tree.
  Validate its tool and account and pin the approved local engine endpoint and
  reviewed image digest before asking dgs to unlock. Apply the same endpoint
  to every operation in the session. Use trusted host executables for dgs and
  the engine client. Ambient engine, image, and credential overrides must not
  supersede the profile. Resolve the selected tool to a known executable in
  the image and pass arguments directly. Build its environment from declared
  fields and verify account, service endpoint, and credential
  precedence for the supported CLI version. Reject routing overrides that
  bypass a bound profile. Provider permissions remain the authorization
  boundary. Explicitly mounted project code, hooks, and config that execute
  with credentials are part of the trusted command.
- Start a fresh non-root container with a read-only root, temporary home and
  configuration directories, and no persistent container logs. Mount only
  explicit work inputs. Keep the vault, age identities and engine socket on
  the host. An ordinary shell starts without credentials. An explicitly
  credentialed shell grants the selected profile to that entire session. Resolve
  and validate credentials before creating a container so interactive unlock
  does not use the startup deadline.
- Keep command I/O separate from credential delivery. Attach command I/O before
  the command can start. The supervisor accepts one no-TTY exec relay over
  a private local channel. The credential frame ends at its declared length.
  Early EOF, unknown versions, and duplicate or unexpected fields abort the
  session. The supervisor acknowledges a valid frame and starts the command. The
  host keeps the same control stream open for liveness. Control descriptors
  are closed in the child. Allocate a TTY only for interactive command I/O.
- Map only validated fields to the target child's environment or private tmpfs
  files created with owner-only permissions. Use restrictive container
  capabilities and disable core dumps for credentialed sessions. Keep values
  out of Docker environment metadata, arguments, and debug output.
- Support a profile with multiple entries, such as a source and destination
  for a copy. Use independently scoped cloud credentials. Treat a forwarded
  authentication socket as a grant to use that service and make it explicit.

## 3. Close the session

- Give the supervisor a bounded startup wait. After acceptance, only the host
  launcher sends liveness messages, and only while the command attachment is
  active. EOF on the command's own stdin does not end the attachment. The
  relay forwards liveness messages and the supervisor measures liveness locally
  with a monotonic clock. Document the renewal interval, expiry, and termination
  grace period and verify their combined bound on the running engine.
- On shutdown, closure or expiry, stop the child, escalate after bounded grace,
  and exit the container even if descendants remain. Preserve the command's
  actual exit status when it completes first. Track the exact engine and
  container ID. Explicitly clean up failed starts when reachable and let engine
  auto-removal handle normal exits. A launcher killed before start may leave a
  credential-free container that requires manual cleanup. Automatic cleanup
  targets only an exact container ID owned by the current launch.
- Report a lost session after a cloud request as an unknown result and leave
  any retry to the caller. The provider owns token expiry and revocation.
  Rotation applies to new sessions. The runtime, image and code executed
  with credentials are trusted. Temporary memory can be swapped, and child
  commands can disclose values themselves.

## 4. Verify and deliver

1. In dgs, test selection of a standalone file and multiple archive entries,
   reused ciphertext reads, protected and non-interactive unlock, missing
   records, symlink escape, special files, duplicate member names,
   cumulative limits, and a broken pipe. Check documentation, CLI help and
   architecture guards.
2. With a mock cloud endpoint and synthetic secrets, verify that missing or
   truncated input, a valid frame followed by dgs failure, and a profile
   override never start the command. Exercise ordinary stdin, TTY and exit
   status, another command after rotation, two concurrent isolated sessions,
   and source/destination credentials in one session.
3. Simulate a wrong engine or image, cancelled unlock, interruption between
   create and start, and an initialization timeout. Verify a rejected target
   receives no secret and failed starts yield no credential-bearing container.
4. Test Control-C, detach, control-channel loss, and forced launcher death
   with a child that ignores normal termination. Keep the relay alive in one
   failure test to prove expiry depends on the launcher. Verify the container
   exits within the documented bound and simultaneous sessions survive.
   Inspect launcher diagnostics, the child command line, container metadata,
   logs, and persistent paths for the synthetic secret. Exercise both Linux
   architectures and the intended workstation runtime before publishing.

## Implementation checkpoints

| Checkpoint | Deliverable | Exit condition |
| --- | --- | --- |
| 1 | Runtime prototype with synthetic input | Separate command I/O and credential channels work, and the runtime meets the documented exit bound after launcher death. |
| 2 | Generic dgs credential delivery | Freeze the versioned pipe contract and the request limits. Pass vault selection, unlock, complete-frame, and failure tests without a container dependency. |
| 3 | Local single-command integration | Run one approved command against a mock service. Reject invalid selections and targets before releasing credentials. Verify output, exit status, and cleanup. |
| 4 | Complete local workflow | Verify credentialed shell, multi-entry profiles, rotation, concurrent sessions, and both Linux image architectures before publishing the consumer. |

Browser OAuth refresh and write-back, remote engines, and a persistent vault
broker are separate design decisions.
