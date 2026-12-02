import assert from "node:assert/strict";
import test from "node:test";
import { requestTurnCredentials } from "../src/turn-credentials.js";

test("requests TURN credentials with a 24-hour TTL", async () => {
  let requestedURL;
  let requestOptions;
  const fetchStub = async (url, options) => {
    requestedURL = url;
    requestOptions = options;
    return new Response("{}", { status: 201 });
  };

  const response = await requestTurnCredentials(
    { TURN_KEY_ID: "test-key-id", TURN_KEY_API_TOKEN: "test-key-secret" },
    fetchStub
  );

  assert.equal(
    requestedURL,
    "https://rtc.live.cloudflare.com/v1/turn/keys/test-key-id/credentials/generate-ice-servers"
  );
  assert.equal(requestOptions.method, "POST");
  assert.equal(requestOptions.headers.Authorization, "Bearer test-key-secret");
  assert.equal(requestOptions.headers["Content-Type"], "application/json");
  assert.deepEqual(JSON.parse(requestOptions.body), { ttl: 86_400 });
  assert.equal(response.status, 201);
});
