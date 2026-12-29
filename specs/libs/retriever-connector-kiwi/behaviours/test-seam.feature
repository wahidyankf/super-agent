Feature: Kiwi test seam client
  The Kiwi test seam trusts only the certificate in its CA file, and it refuses redirects. A CA file that holds no
  certificate is refused, and the refusal names the variable and never the local path of the file. The environment
  variables of the seam are read and checked by the configuration adapter, which is covered in the app's behaviour
  specs.

  # Behaviour: KIW-044
  # Exemption(e2e): the library is built into the retriever binary and has no process of its own at this level; alternative-proof: retriever-cli:test:e2e
  @e2e-exempt
  Scenario: A CA file with a valid certificate gives a client that trusts only that certificate and refuses redirects
    Given a CA file that holds one certificate
    When the caller builds the client from the file
    Then the client trusts only the certificate of the file
    And the client refuses redirects

  # Behaviour: KIW-045
  # Exemption(e2e): the library is built into the retriever binary and has no process of its own at this level; alternative-proof: retriever-cli:test:e2e
  @e2e-exempt
  Scenario: A CA file that holds no certificate is refused without showing its path
    Given a CA file that holds no certificate
    When the caller builds the client from the file
    Then the build fails
    And the message does not show the path of the file
