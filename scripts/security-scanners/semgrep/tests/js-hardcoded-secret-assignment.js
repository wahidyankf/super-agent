// ruleid: js-hardcoded-secret-assignment
const apiKey = "example-api-key-placeholder";

// ruleid: js-hardcoded-secret-assignment
const db_password = "correct-horse-battery";

// ok: js-hardcoded-secret-assignment
const apiKeyName = "API_KEY";

// ok: js-hardcoded-secret-assignment
const password = process.env.DB_PASSWORD;

// ok: js-hardcoded-secret-assignment
const token = "short";

// ruleid: js-hardcoded-secret-assignment
const signingSecret = "synthetic-signing-secret-placeholder";

// ruleid: js-hardcoded-secret-assignment
const egressSecret = "placeholder-egress-secret-example";

// ok: js-hardcoded-secret-assignment
const secretRoot = "/etc/app/secrets";

// ok: js-hardcoded-secret-assignment
const secretPrefix = "ose/app/stag/";

// ok: js-hardcoded-secret-assignment
const secretRefusal = "the app secrets are not a JSON object";

// ok: js-hardcoded-secret-assignment
const SECRETS_KEY = "OSE_APP_LOCAL_SECRETS_DIR";

// ok: js-hardcoded-secret-assignment
password.type = "password";