# The behaviour suite runner runs one level of one library's corpus with godog. Every suite that uses it is held to the
# same rules, so a scenario or a step definition cannot drop out of a run unnoticed.
Feature: Behaviour suite runner
  A suite test names a feature directory and the steps of one scenario, and the runner runs the corpus.
  The run fails unless every scenario that is expected runs, and every step definition is used.

  # Behaviour: TK-080
  # Exemption(e2e): the runner is linked into tests and has no process boundary of its own; alternative-proof: go-retriever-testkit:test:integration TestIntegrationBehaviours
  @e2e-exempt
  Scenario: A corpus whose every step is defined passes
    Given a directory with a plain scenario and an outline of two rows
    When the suite runs with a definition for every step
    Then the run passes after 3 scenarios

  # Behaviour: TK-081
  # Exemption(integration): the behaviour has no file, process, or network boundary; it is a pure in-memory rule; alternative-proof: go-retriever-testkit:test:unit TestUnitBehaviours
  @integration-exempt
  # Exemption(e2e): the runner is linked into tests and has no process boundary of its own; alternative-proof: go-retriever-testkit:test:unit TestUnitBehaviours
  @e2e-exempt
  Scenario Outline: A run that breaks a rule of the suite is refused
    Given a suite with "<fault>"
    When the suite is checked
    Then the check reports "<failure>"

    Examples:
      | fault                                   | failure              |
      | a step that no definition matches       | a failed suite       |
      | a step that returns an error            | a failed suite       |
      | a teardown that returns an error        | a failed suite       |
      | a tag that leaves out an expected case  | a wrong count        |
      | a step definition that matches no step  | an unused step       |
      | a feature directory that does not exist | an unreadable corpus |

  # Behaviour: TK-082
  # Exemption(integration): the behaviour has no file, process, or network boundary; it is a pure in-memory rule; alternative-proof: go-retriever-testkit:test:unit TestUnitBehaviours
  @integration-exempt
  # Exemption(e2e): the runner is linked into tests and has no process boundary of its own; alternative-proof: go-retriever-testkit:test:unit TestUnitBehaviours
  @e2e-exempt
  Scenario: A scenario with the excused tag is neither run nor counted
    Given a corpus with one scenario that carries the excused tag
    When the suite runs with that tag filtered and excused
    Then the run passes and the tagged scenario did not run

  # Behaviour: TK-083
  # Exemption(integration): the behaviour has no file, process, or network boundary; it is a pure in-memory rule; alternative-proof: go-retriever-testkit:test:unit TestUnitBehaviours
  @integration-exempt
  # Exemption(e2e): the runner is linked into tests and has no process boundary of its own; alternative-proof: go-retriever-testkit:test:unit TestUnitBehaviours
  @e2e-exempt
  Scenario: Each scenario has its own world, which is torn down
    Given a suite of 4 scenarios that counts its worlds and teardowns
    When the suite runs
    Then 4 worlds are built and 4 are torn down
