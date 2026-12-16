# Ordinary Outline writes: creating and changing documents, comments, and pins. Each one sends exactly one request. The
# wiki's own answer, such as a refusal, is the only check on a change.
Feature: Outline writes
  As a person who adds to and edits an Outline wiki from the command line
  I want each write to send exactly one request when it runs
  So that a change reaches the wiki once, and a refusal from the wiki is reported as it is

  Background:
    Given the environment variable "EXAMPLE_OUTLINE_API_KEY" is set to "synthetic-outline-key"
    And the stub Outline server holds these documents:
      | id    | collection | parent | title | markdown           |
      | d0c1d0c1-0000-4000-8000-000000000001 | 1c1c1c1c-0000-4000-8000-000000000001         |        | Setup | Synthetic body one |
    And the stub Outline server holds these collections:
      | id | name      |
      | 1c1c1c1c-0000-4000-8000-000000000001 | Synthetic |

  # Behaviour: CLI-484
  Scenario: Creating a document sends one request that carries its title
    Given the sources catalog holds these sources:
      | id              | kind    | tags | endpoint                  | credential_env          | identity_env |
      | example-outline | outline | wiki | https://docs.example.test | EXAMPLE_OUTLINE_API_KEY |              |
    When I run "retriever outline documents create --title Synthetic-note --text Synthetic --collection-id 1c1c1c1c-0000-4000-8000-000000000001 --source example-outline"
    Then the exit status is 0
    And the stub Outline server received 1 request to "documents.create"
    And the stub Outline server's last request to "documents.create" body contains "Synthetic-note"

  # Behaviour: CLI-485
  Scenario: A comment sends one request that carries its text
    Given the sources catalog holds these sources:
      | id              | kind    | tags | endpoint                  | credential_env          | identity_env |
      | example-outline | outline | wiki | https://docs.example.test | EXAMPLE_OUTLINE_API_KEY |              |
    When I run "retriever outline comments create d0c1d0c1-0000-4000-8000-000000000001 --text Synthetic-comment --source example-outline"
    Then the exit status is 0
    And the stub Outline server received 1 request to "comments.create"
    And the stub Outline server's last request to "comments.create" body contains "Synthetic-comment"

  # Behaviour: CLI-486
  Scenario: Pinning a document sends one request
    Given the sources catalog holds these sources:
      | id              | kind    | tags | endpoint                  | credential_env          | identity_env |
      | example-outline | outline | wiki | https://docs.example.test | EXAMPLE_OUTLINE_API_KEY |              |
    When I run "retriever outline pins create d0c1d0c1-0000-4000-8000-000000000001 --source example-outline"
    Then the exit status is 0
    And the stub Outline server received 1 request

  # Behaviour: CLI-487
  Scenario Outline: An ordinary Outline write sends exactly one request to its own endpoint
    Given the sources catalog holds these sources:
      | id              | kind    | tags | endpoint                  | credential_env          | identity_env |
      | example-outline | outline | wiki | https://docs.example.test | EXAMPLE_OUTLINE_API_KEY |              |
    When I run "retriever outline <command> --source example-outline"
    Then the exit status is 0
    And the stub Outline server received 1 request to "<method>"

    Examples:
      | command                                                                                                | method                         |
      | documents duplicate d0c1d0c1-0000-4000-8000-000000000001                                               | documents.duplicate            |
      | documents move d0c1d0c1-0000-4000-8000-000000000001 --collection-id 1c1c1c1c-0000-4000-8000-000000000001 | documents.move                 |
      | documents unpublish d0c1d0c1-0000-4000-8000-000000000001                                               | documents.unpublish            |
      | documents restore d0c1d0c1-0000-4000-8000-000000000001                                                 | documents.restore              |
      | collections create Synthetic-collection                                                                | collections.create             |
      | collections update 1c1c1c1c-0000-4000-8000-000000000001 --name Renamed-collection                       | collections.update             |
      | collections duplicate 1c1c1c1c-0000-4000-8000-000000000001                                             | collections.duplicate          |
      | comments update 44444444-4444-4444-8444-444444444444 --text Synthetic-edit                              | comments.update                |
      | comments resolve 44444444-4444-4444-8444-444444444444                                                  | comments.resolve               |
      | comments unresolve 44444444-4444-4444-8444-444444444444                                                | comments.unresolve             |
      | pins delete c1000000-0000-4000-8000-000000000001                                                       | pins.delete                    |
      | stars create --document-id d0c1d0c1-0000-4000-8000-000000000001                                        | stars.create                   |
      | templates create --title Synthetic-template                                                            | templates.create               |
      | templates restore 7e7e7e7e-0000-4000-8000-000000000001                                                 | templates.restore              |
      | groups create Synthetic-group                                                                           | groups.create                  |
      | groups update 6a6a6a6a-0000-4000-8000-000000000001 --name Renamed-group                                | groups.update                  |
      | teams update --name Renamed-team                                                                       | teams.update                   |
      | users activate 5e52e52e-0000-4000-8000-000000000002                                                    | users.activate                 |
      | users update-role 5e52e52e-0000-4000-8000-000000000002 --role admin                                    | users.update_role              |
      | documents add-user d0c1d0c1-0000-4000-8000-000000000001 --user-id 5e52e52e-0000-4000-8000-000000000002  | documents.add_user             |
      | collections add-user 1c1c1c1c-0000-4000-8000-000000000001 --user-id 5e52e52e-0000-4000-8000-000000000002 | collections.add_user         |
      | groups add-user 6a6a6a6a-0000-4000-8000-000000000001 --user-id 5e52e52e-0000-4000-8000-000000000002    | groups.add_user                |
      | access-requests create d0c1d0c1-0000-4000-8000-000000000001                                            | accessRequests.create          |
      | access-requests approve a1000000-0000-4000-8000-000000000001                                           | accessRequests.approve         |
      | revisions update e0e0e0e0-0000-4000-8000-000000000001 --name Renamed-revision                          | revisions.update               |
      | imports cancel 1a1a1a1a-0000-4000-8000-000000000001                                                    | imports.cancel                 |
      | oauth-clients update 0c0c0c0c-0000-4000-8000-000000000001 --name Renamed-client                        | oauthClients.update            |
      | integrations update b4000000-0000-4000-8000-000000000018 --url https://hooks.example.test/synthetic/new | integrations.update          |
      | authentication-providers start-group-sync 9b9b9b9b-0000-4000-8000-000000000001                         | authenticationProviders.startGroupSync |

  # Behaviour: CLI-488
  Scenario: A write that the wiki refuses reports the refusal and is sent once
    Given the sources catalog holds these sources:
      | id              | kind    | tags | endpoint                  | credential_env          | identity_env |
      | example-outline | outline | wiki | https://docs.example.test | EXAMPLE_OUTLINE_API_KEY |              |
    And the stub Outline server answers "documents.update" with status 403
    When I run "retriever --output json outline documents update d0c1d0c1-0000-4000-8000-000000000001 --title Renamed --source example-outline"
    Then the exit status is 2
    And the standard error is a JSON error with the code "retriever.outline.access_denied" and retryable false
    And the stub Outline server received 1 request to "documents.update"

  # Behaviour: CLI-518
  Scenario Outline: With RETRIEVER_READ_ONLY set to a truthy value, a change is refused before any request
    Given the environment variable "RETRIEVER_READ_ONLY" is set to "<value>"
    Given the sources catalog holds these sources:
      | id              | kind    | tags | endpoint                  | credential_env          | identity_env |
      | example-outline | outline | wiki | https://docs.example.test | EXAMPLE_OUTLINE_API_KEY |              |
    When I run "retriever --output json outline documents create --title Synthetic-note --text Synthetic --collection-id 1c1c1c1c-0000-4000-8000-000000000001 --source example-outline"
    Then the exit status is 2
    And the standard error is a JSON error with the code "retriever.outline.read_only" and retryable false
    And the stub Outline server received no requests

    Examples:
      | value |
      | 1     |
      | true  |
      | yes   |
      | TRUE  |

  # Behaviour: CLI-519
  Scenario Outline: With RETRIEVER_READ_ONLY set, each kind of change is refused before any request
    Given the environment variable "RETRIEVER_READ_ONLY" is set to "1"
    Given the sources catalog holds these sources:
      | id              | kind    | tags | endpoint                  | credential_env          | identity_env |
      | example-outline | outline | wiki | https://docs.example.test | EXAMPLE_OUTLINE_API_KEY |              |
    When I run "retriever --output json outline <command> --source example-outline"
    Then the exit status is 2
    And the standard error is a JSON error with the code "retriever.outline.read_only" and retryable false
    And the stub Outline server received no requests

    Examples:
      | command                                                                                                |
      | documents update d0c1d0c1-0000-4000-8000-000000000001 --title Renamed                                  |
      | documents unpublish d0c1d0c1-0000-4000-8000-000000000001                                               |
      | collections create Synthetic-collection                                                                |
      | pins delete c1000000-0000-4000-8000-000000000001                                                       |
      | users update-role 5e52e52e-0000-4000-8000-000000000002 --role admin                                    |

  # Behaviour: CLI-520
  Scenario: With RETRIEVER_READ_ONLY set, a change that names no source is refused as read-only
    Given the environment variable "RETRIEVER_READ_ONLY" is set to "1"
    Given the sources catalog holds these sources:
      | id              | kind    | tags | endpoint                  | credential_env          | identity_env |
      | example-outline | outline | wiki | https://docs.example.test | EXAMPLE_OUTLINE_API_KEY |              |
    When I run "retriever --output json outline documents update d0c1d0c1-0000-4000-8000-000000000001 --title Renamed"
    Then the exit status is 2
    And the standard error is a JSON error with the code "retriever.outline.read_only" and retryable false
    And the stub Outline server received no requests

  # Behaviour: CLI-521
  Scenario: With RETRIEVER_READ_ONLY set, a read still runs
    Given the environment variable "RETRIEVER_READ_ONLY" is set to "1"
    Given the sources catalog holds these sources:
      | id              | kind    | tags | endpoint                  | credential_env          | identity_env |
      | example-outline | outline | wiki | https://docs.example.test | EXAMPLE_OUTLINE_API_KEY |              |
    When I run "retriever outline collections list --source example-outline"
    Then the exit status is 0
    And the stub Outline server received 1 request to "collections.list"

  # Behaviour: CLI-522
  Scenario Outline: A value that is not truthy leaves writes on
    Given the environment variable "RETRIEVER_READ_ONLY" is set to "<value>"
    Given the sources catalog holds these sources:
      | id              | kind    | tags | endpoint                  | credential_env          | identity_env |
      | example-outline | outline | wiki | https://docs.example.test | EXAMPLE_OUTLINE_API_KEY |              |
    When I run "retriever outline documents create --title Synthetic-note --text Synthetic --collection-id 1c1c1c1c-0000-4000-8000-000000000001 --source example-outline"
    Then the exit status is 0
    And the stub Outline server received 1 request to "documents.create"

    Examples:
      | value |
      |       |
      | 0     |
      | false |
      | FALSE |

  # Behaviour: CLI-523
  Scenario: An env file cannot turn on read-only mode
    Given the env file ".env.local" holds these lines:
      """
      EXAMPLE_OUTLINE_API_KEY=synthetic-outline-key
      RETRIEVER_READ_ONLY=1
      """
    Given the sources catalog holds these sources:
      | id              | kind    | tags | endpoint                  | credential_env          | identity_env |
      | example-outline | outline | wiki | https://docs.example.test | EXAMPLE_OUTLINE_API_KEY |              |
    When I run "retriever outline documents create --title Synthetic-note --text Synthetic --collection-id 1c1c1c1c-0000-4000-8000-000000000001 --source example-outline"
    Then the exit status is 0
    And the stub Outline server received 1 request to "documents.create"

  # Behaviour: CLI-541
  Scenario: With RETRIEVER_READ_ONLY set in the process, an env file line of false leaves writes refused
    Given the environment variable "RETRIEVER_READ_ONLY" is set to "1"
    Given the env file ".env.local" holds these lines:
      """
      EXAMPLE_OUTLINE_API_KEY=synthetic-outline-key
      RETRIEVER_READ_ONLY=false
      """
    Given the sources catalog holds these sources:
      | id              | kind    | tags | endpoint                  | credential_env          | identity_env |
      | example-outline | outline | wiki | https://docs.example.test | EXAMPLE_OUTLINE_API_KEY |              |
    When I run "retriever --output json outline documents create --title Synthetic-note --text Synthetic --collection-id 1c1c1c1c-0000-4000-8000-000000000001 --source example-outline"
    Then the exit status is 2
    And the standard output is empty
    And the standard error is a JSON error with the code "retriever.outline.read_only" and retryable false
    And the stub Outline server received no requests

  # Behaviour: CLI-524
  Scenario: With RETRIEVER_READ_ONLY set, the MCP server offers no write tool and still offers the reads
    Given the environment variable "RETRIEVER_READ_ONLY" is set to "1"
    Given the sources catalog holds these sources:
      | id              | kind    | tags | endpoint                  | credential_env          | identity_env |
      | example-outline | outline | wiki | https://docs.example.test | EXAMPLE_OUTLINE_API_KEY |              |
    And an MCP client starts "retriever mcp"
    When the client lists the tools
    Then the tool list has the tool "list_documents"
    And the tool list has no tool named "create_document"
    And the tool list has no tool named "delete_document"

  # Behaviour: CLI-525
  Scenario: A dry run of a delete prints its plan and sends no request
    Given the sources catalog holds these sources:
      | id              | kind    | tags | endpoint                  | credential_env          | identity_env |
      | example-outline | outline | wiki | https://docs.example.test | EXAMPLE_OUTLINE_API_KEY |              |
    When I run "retriever outline documents delete d0c1d0c1-0000-4000-8000-000000000001 --source example-outline --dry-run"
    Then the exit status is 0
    And the standard output contains "dry run: no request was sent"
    And the standard output contains "operation: documents.delete"
    And the standard output contains "documentId: d0c1d0c1-0000-4000-8000-000000000001"
    And the stub Outline server received no requests

  # Behaviour: CLI-526
  Scenario: A dry run still plans with RETRIEVER_READ_ONLY set, because a plan changes nothing
    Given the environment variable "RETRIEVER_READ_ONLY" is set to "1"
    Given the sources catalog holds these sources:
      | id              | kind    | tags | endpoint                  | credential_env          | identity_env |
      | example-outline | outline | wiki | https://docs.example.test | EXAMPLE_OUTLINE_API_KEY |              |
    When I run "retriever outline documents update d0c1d0c1-0000-4000-8000-000000000001 --title Renamed --source example-outline --dry-run"
    Then the exit status is 0
    And the standard output contains "operation: documents.update"
    And the stub Outline server received no requests

  # Behaviour: CLI-527
  Scenario: A dry run in JSON mode is a versioned document that says it is a dry run
    Given the sources catalog holds these sources:
      | id              | kind    | tags | endpoint                  | credential_env          | identity_env |
      | example-outline | outline | wiki | https://docs.example.test | EXAMPLE_OUTLINE_API_KEY |              |
    When I run "retriever --output json outline documents archive d0c1d0c1-0000-4000-8000-000000000001 --source example-outline --dry-run"
    Then the exit status is 0
    And the standard output contains "dry_run"
    And the standard output contains "schemaVersion"
    And the standard output contains "destructive"
    And the standard error is empty
    And the stub Outline server received no requests

  # Behaviour: CLI-528
  Scenario: A dry run of an integration shows the host of its URL and never the path
    Given the sources catalog holds these sources:
      | id              | kind    | tags | endpoint                  | credential_env          | identity_env |
      | example-outline | outline | wiki | https://docs.example.test | EXAMPLE_OUTLINE_API_KEY |              |
    When I run "retriever outline integrations create https://hooks.example.test/synthetic/path --type post --service matomo --source example-outline --dry-run"
    Then the exit status is 0
    And the standard output contains "host hooks.example.test"
    And the standard output does not contain "/synthetic/path"
    And the stub Outline server received no requests

  # Behaviour: CLI-529
  Scenario: A dry run of a delete with a secret code does not show the code
    Given the sources catalog holds these sources:
      | id              | kind    | tags | endpoint                  | credential_env          | identity_env |
      | example-outline | outline | wiki | https://docs.example.test | EXAMPLE_OUTLINE_API_KEY |              |
    When I run "retriever outline teams delete SyntheticDeleteCode --source example-outline --dry-run"
    Then the exit status is 0
    And the standard output contains "code: (value not shown)"
    And the standard output does not contain "SyntheticDeleteCode"
    And the stub Outline server received no requests

  # Behaviour: CLI-530
  Scenario: A dry run with no source is refused as the change would be
    Given the sources catalog holds these sources:
      | id              | kind    | tags | endpoint                  | credential_env          | identity_env |
      | example-outline | outline | wiki | https://docs.example.test | EXAMPLE_OUTLINE_API_KEY |              |
    When I run "retriever --output json outline documents delete d0c1d0c1-0000-4000-8000-000000000001 --dry-run"
    Then the exit status is 2
    And the standard output is empty
    And the standard error is a JSON error with the code "retriever.outline.source_required" and retryable false

  # Behaviour: CLI-531
  Scenario: A dry run with a bad argument is refused with the change's own code
    Given the sources catalog holds these sources:
      | id              | kind    | tags | endpoint                  | credential_env          | identity_env |
      | example-outline | outline | wiki | https://docs.example.test | EXAMPLE_OUTLINE_API_KEY |              |
    When I run "retriever --output json outline documents delete a.b --source example-outline --dry-run"
    Then the exit status is 2
    And the standard output is empty
    And the standard error is a JSON error with the code "retriever.outline.invalid_document_id" and retryable false
    And the stub Outline server received no requests

  # Behaviour: CLI-532
  Scenario: A dry run of a read is a usage error and sends no request
    Given the sources catalog holds these sources:
      | id              | kind    | tags | endpoint                  | credential_env          | identity_env |
      | example-outline | outline | wiki | https://docs.example.test | EXAMPLE_OUTLINE_API_KEY |              |
    When I run "retriever --output json outline collections list --source example-outline --dry-run"
    Then the exit status is 2
    And the standard output is empty
    And the standard error is a JSON error with the code "retriever.outline.usage_invalid_argument" and retryable false
    And the stub Outline server received no requests

  # Behaviour: CLI-549
  Scenario: A document create sends the full-width switch when it is given
    Given the sources catalog holds these sources:
      | id              | kind    | tags | endpoint                  | credential_env          | identity_env |
      | example-outline | outline | wiki | https://docs.example.test | EXAMPLE_OUTLINE_API_KEY |              |
    When I run "retriever outline documents create --title Synthetic-wide --full-width true --collection-id 1c1c1c1c-0000-4000-8000-000000000001 --source example-outline"
    Then the exit status is 0
    And the stub Outline server received 1 request to "documents.create"
    And the stub Outline server's last request to "documents.create" has the field "fullWidth" equal to true

  # Behaviour: CLI-550
  Scenario: A document create without the full-width switch sends no full-width field
    Given the sources catalog holds these sources:
      | id              | kind    | tags | endpoint                  | credential_env          | identity_env |
      | example-outline | outline | wiki | https://docs.example.test | EXAMPLE_OUTLINE_API_KEY |              |
    When I run "retriever outline documents create --title Synthetic-note --collection-id 1c1c1c1c-0000-4000-8000-000000000001 --source example-outline"
    Then the exit status is 0
    And the stub Outline server's last request to "documents.create" has the field "fullWidth" equal to absent

  # Behaviour: CLI-551
  Scenario: A display-only document update sends no title and no text
    Given the sources catalog holds these sources:
      | id              | kind    | tags | endpoint                  | credential_env          | identity_env |
      | example-outline | outline | wiki | https://docs.example.test | EXAMPLE_OUTLINE_API_KEY |              |
    When I run "retriever outline documents update d0c1d0c1-0000-4000-8000-000000000001 --full-width false --source example-outline"
    Then the exit status is 0
    And the stub Outline server received 1 request to "documents.update"
    And the stub Outline server's last request to "documents.update" has the field "fullWidth" equal to false
    And the stub Outline server's last request to "documents.update" has the field "title" equal to absent
    And the stub Outline server's last request to "documents.update" has the field "text" equal to absent

  # Behaviour: CLI-552
  Scenario: A document update sends the insights switch as Outline's insightsEnabled
    Given the sources catalog holds these sources:
      | id              | kind    | tags | endpoint                  | credential_env          | identity_env |
      | example-outline | outline | wiki | https://docs.example.test | EXAMPLE_OUTLINE_API_KEY |              |
    When I run "retriever outline documents update d0c1d0c1-0000-4000-8000-000000000001 --insights false --source example-outline"
    Then the exit status is 0
    And the stub Outline server received 1 request to "documents.update"
    And the stub Outline server's last request to "documents.update" has the field "insightsEnabled" equal to false

  # Behaviour: CLI-553
  Scenario: A document update that changes nothing is refused before any request
    Given the sources catalog holds these sources:
      | id              | kind    | tags | endpoint                  | credential_env          | identity_env |
      | example-outline | outline | wiki | https://docs.example.test | EXAMPLE_OUTLINE_API_KEY |              |
    When I run "retriever --output json outline documents update d0c1d0c1-0000-4000-8000-000000000001 --source example-outline"
    Then the exit status is 2
    And the standard output is empty
    And the standard error is a JSON error with the code "retriever.outline.missing_argument" and retryable false
    And the stub Outline server received no requests

  # Behaviour: CLI-554
  Scenario: A document move to the top of its collection sends a null parent
    Given the sources catalog holds these sources:
      | id              | kind    | tags | endpoint                  | credential_env          | identity_env |
      | example-outline | outline | wiki | https://docs.example.test | EXAMPLE_OUTLINE_API_KEY |              |
    When I run "retriever outline documents move d0c1d0c1-0000-4000-8000-000000000001 --parent-document-id= --source example-outline"
    Then the exit status is 0
    And the stub Outline server received 1 request to "documents.move"
    And the stub Outline server's last request to "documents.move" has the field "parentDocumentId" equal to null

  # Behaviour: CLI-555
  Scenario: A document move under itself is refused before any request
    Given the sources catalog holds these sources:
      | id              | kind    | tags | endpoint                  | credential_env          | identity_env |
      | example-outline | outline | wiki | https://docs.example.test | EXAMPLE_OUTLINE_API_KEY |              |
    When I run "retriever --output json outline documents move d0c1d0c1-0000-4000-8000-000000000001 --parent-document-id d0c1d0c1-0000-4000-8000-000000000001 --source example-outline"
    Then the exit status is 2
    And the standard output is empty
    And the standard error is a JSON error with the code "retriever.outline.same_document" and retryable false
    And the stub Outline server received no requests

  # Behaviour: CLI-556
  Scenario: A collection update that changes nothing is refused before any request
    Given the sources catalog holds these sources:
      | id              | kind    | tags | endpoint                  | credential_env          | identity_env |
      | example-outline | outline | wiki | https://docs.example.test | EXAMPLE_OUTLINE_API_KEY |              |
    When I run "retriever --output json outline collections update 1c1c1c1c-0000-4000-8000-000000000001 --source example-outline"
    Then the exit status is 2
    And the standard output is empty
    And the standard error is a JSON error with the code "retriever.outline.missing_argument" and retryable false
    And the stub Outline server received no requests

  # Behaviour: CLI-557
  Scenario: A collection update with an empty description sends the empty description
    Given the sources catalog holds these sources:
      | id              | kind    | tags | endpoint                  | credential_env          | identity_env |
      | example-outline | outline | wiki | https://docs.example.test | EXAMPLE_OUTLINE_API_KEY |              |
    When I run "retriever outline collections update 1c1c1c1c-0000-4000-8000-000000000001 --description= --source example-outline"
    Then the exit status is 0
    And the stub Outline server received 1 request to "collections.update"
    And the stub Outline server's last request to "collections.update" body contains "description"
