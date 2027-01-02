# The three test seams of the Outline, Kiwi, and Jira adapters. The startup read checks their variables, and the scenarios run
# in process with a fake CA file reader, so they read no real file. They run at the unit and integration levels.
Feature: Test seam settings
  An operator may point an adapter at a local test server by setting its seam variables. With no seam variable set, every
  seam is off and reads no file. A bad setting stops every command with a message that names its variable, and it never
  names the local path of a CA file. A CA file is read only after the settings that need it are checked.

  # Behaviour: CLI-582
  # Exemption(e2e): the built binary does not expose which test seams are on or whether a CA file was read; alternative-proof: retriever-cli:test:integration TestIntegrationBehaviours
  @e2e-exempt
  Scenario: With no seam variable set every seam is off, reads no file, and returns no error
    Given an environment with no seam variable set
    When the startup read checks the test seams
    Then every test seam is off
    And no CA file is read
    And no error is returned

  # Behaviour: CLI-583
  # Exemption(e2e): the built binary does not expose which test seams are on or whether a CA file was read; alternative-proof: retriever-cli:test:integration TestIntegrationBehaviours
  @e2e-exempt
  Scenario: The Kiwi seam reads only its own variables and never the Outline ones
    Given an environment that sets the Outline seam variables and no Kiwi seam variable
    When the startup read checks the Kiwi seam
    Then the Kiwi seam is off

  # Behaviour: CLI-584
  # Exemption(e2e): the built binary does not expose which test seams are on or whether a CA file was read; alternative-proof: retriever-cli:test:integration TestIntegrationBehaviours
  @e2e-exempt
  Scenario Outline: A bad seam setting stops the command with a message that names its variable
    Given a seam setting that is <setting>
    When the startup read checks the test seams
    Then the startup read refuses with an error that names a seam variable
    And no CA file is read

    Examples:
      | setting                                                         |
      | a CA file without a base address                                |
      | a timeout without a base address                                |
      | a base address that does not parse                              |
      | a plain HTTP base address                                       |
      | a base address with user information                            |
      | a base address that is a host name and not a loopback address   |
      | a base address with no CA file                                  |
      | a timeout that is not a duration                                |
      | a timeout of zero                                               |

  # Behaviour: CLI-585
  # Exemption(e2e): the scenario runs in process with a fake CA reader; alternative-proof: retriever-cli:test:integration TestIntegrationBehaviours
  @e2e-exempt
  Scenario: A Kiwi CA file that is missing names only the variable and not its path
    Given a Kiwi seam whose CA file variable names a file that does not exist
    When the startup read checks the Kiwi seam
    Then the message names the CA file variable
    And the message does not show the path of the file
