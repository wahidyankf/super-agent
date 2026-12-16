# Outline attachments: download an attachment to a local file, and upload a local file as an attachment. A download writes
# one local file and reads the source; an upload sends one file to the wiki. Both refuse a bad address or a bad path before
# any request is sent. The file is synthetic, and the stub answers from a fixed attachment.
Feature: Outline attachments
  As a person who moves files between a local folder and an Outline wiki
  I want to download an attachment to a file and to upload a file as an attachment
  So that the bytes arrive once, and no address, path, or size outside the rules reaches the disk or the wiki

  Background:
    Given the environment variable "EXAMPLE_OUTLINE_API_KEY" is set to "synthetic-outline-key"
    And the sources catalog holds these sources:
      | id              | kind    | tags | endpoint                  | credential_env          | identity_env |
      | example-outline | outline | wiki | https://docs.example.test | EXAMPLE_OUTLINE_API_KEY |              |
    And the stub Outline server holds these documents:
      | id    | collection | parent | title | markdown           |
      | d0c1d0c1-0000-4000-8000-000000000001 | 1c1c1c1c-0000-4000-8000-000000000001 |        | Setup | Synthetic body one |

  # Behaviour: CLI-565
  Scenario: Downloading an attachment writes its bytes to the file named by --out
    When I run "retriever outline attachments get a7a7a7a7-0000-4000-8000-000000000001 --out out/synthetic.txt --source example-outline"
    Then the exit status is 0
    And the output folder "out" holds the file "synthetic.txt"
    And the file "synthetic.txt" in the output folder "out" contains "Synthetic attachment body"
    And the stub Outline server received 1 request to "attachments.redirect"

  # Behaviour: CLI-566
  Scenario: A read-only run still downloads an attachment, because a download changes nothing in the wiki
    Given the environment variable "RETRIEVER_READ_ONLY" is set to "1"
    When I run "retriever outline attachments get a7a7a7a7-0000-4000-8000-000000000001 --out out/synthetic.txt --source example-outline"
    Then the exit status is 0
    And the output folder "out" holds the file "synthetic.txt"

  # Behaviour: CLI-567
  Scenario: A download refuses an --out path that names an existing folder, before any request
    Given the output folder "out" already holds a file named "keep.txt" with the text "Keep"
    When I run "retriever outline attachments get a7a7a7a7-0000-4000-8000-000000000001 --out out --source example-outline"
    Then the exit status is 2
    And the stub Outline server received no requests

  # Behaviour: CLI-568
  Scenario: A download refuses a redirect to another host and sends no request to it
    Given the stub Outline server redirects "attachments.redirect" to "https://files.example.test/synthetic.txt"
    When I run "retriever outline attachments get a7a7a7a7-0000-4000-8000-000000000001 --out out/synthetic.txt --source example-outline"
    Then the exit status is 2
    And the stub Outline server received 1 request to "attachments.redirect"
    And the output folder "out" holds no files

  # Behaviour: CLI-569
  Scenario: An upload creates the attachment and sends the file once to its upload address
    Given the output folder "in" already holds a file named "synthetic.txt" with the text "Synthetic upload body"
    When I run "retriever outline attachments upload in/synthetic.txt --document-id d0c1d0c1-0000-4000-8000-000000000001 --source example-outline"
    Then the exit status is 0
    And the standard output contains "a7a7a7a7-0000-4000-8000-000000000001"
    And the stub Outline server received 1 request to "attachments.create"
    And the stub Outline server received 1 request to "attachments.upload"

  # Behaviour: CLI-570
  Scenario: A read-only run refuses an upload before any request
    Given the environment variable "RETRIEVER_READ_ONLY" is set to "1"
    And the output folder "in" already holds a file named "synthetic.txt" with the text "Synthetic upload body"
    When I run "retriever outline attachments upload in/synthetic.txt --document-id d0c1d0c1-0000-4000-8000-000000000001 --source example-outline"
    Then the exit status is 2
    And the stub Outline server received no requests

  # Behaviour: CLI-571
  Scenario: A dry run of an upload plans the change and sends no request
    Given the output folder "in" already holds a file named "synthetic.txt" with the text "Synthetic upload body"
    When I run "retriever --dry-run outline attachments upload in/synthetic.txt --document-id d0c1d0c1-0000-4000-8000-000000000001 --source example-outline"
    Then the exit status is 0
    And the standard output contains "dry run: no request was sent"
    And the stub Outline server received no requests

  # Behaviour: CLI-572
  Scenario: An upload over the attachment size limit is refused before any request
    Given the output folder "in" already holds a file named "big.bin" of 26214401 bytes
    When I run "retriever outline attachments upload in/big.bin --document-id d0c1d0c1-0000-4000-8000-000000000001 --source example-outline"
    Then the exit status is 2
    And the stub Outline server received no requests

  # Behaviour: CLI-573
  Scenario: An upload whose upload address names a private address is refused before the file is sent
    Given the stub Outline server answers "attachments.create" with an upload address on a private network address
    And the output folder "in" already holds a file named "synthetic.txt" with the text "Synthetic upload body"
    When I run "retriever outline attachments upload in/synthetic.txt --document-id d0c1d0c1-0000-4000-8000-000000000001 --source example-outline"
    Then the exit status is 2
    And the stub Outline server received 1 request to "attachments.create"
    And the stub Outline server received 0 requests to "attachments.upload"

  # Behaviour: CLI-574
  Scenario: An upload of a file that does not exist is refused before any request
    When I run "retriever outline attachments upload in/missing.txt --document-id d0c1d0c1-0000-4000-8000-000000000001 --source example-outline"
    Then the exit status is 2
    And the stub Outline server received no requests

  # Behaviour: CLI-575
  Scenario: The API key never appears in the output of a download or an upload
    Given the output folder "in" already holds a file named "synthetic.txt" with the text "Synthetic upload body"
    When I run "retriever outline attachments get a7a7a7a7-0000-4000-8000-000000000001 --out out/synthetic.txt --source example-outline"
    And I run "retriever outline attachments upload in/synthetic.txt --document-id d0c1d0c1-0000-4000-8000-000000000001 --source example-outline"
    Then the value "synthetic-outline-key" never appears in the standard output, the standard error, or the output folder
