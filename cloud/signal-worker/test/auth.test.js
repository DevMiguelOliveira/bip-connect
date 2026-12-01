import assert from "node:assert/strict";
import test from "node:test";
import {
  generateSecret,
  hashSecret,
  isAuthorized,
  matchesSecret,
} from "../src/auth.js";

const env = {
  SIGNAL_CONTROLLER_AUTH_TOKEN: "controller-secret",
  SIGNAL_HOST_AUTH_TOKEN: "host-secret",
};

function bearerRequest(token) {
  return new Request("https://signal.example/ws", {
    headers: { Authorization: `Bearer ${token}` },
  });
}

test("keeps host and controller credentials separate", () => {
  assert.equal(isAuthorized(bearerRequest(env.SIGNAL_HOST_AUTH_TOKEN), env.SIGNAL_HOST_AUTH_TOKEN), true);
  assert.equal(isAuthorized(bearerRequest(env.SIGNAL_HOST_AUTH_TOKEN), env.SIGNAL_CONTROLLER_AUTH_TOKEN), false);
  assert.equal(isAuthorized(bearerRequest(env.SIGNAL_CONTROLLER_AUTH_TOKEN), env.SIGNAL_CONTROLLER_AUTH_TOKEN), true);
  assert.equal(isAuthorized(bearerRequest(env.SIGNAL_CONTROLLER_AUTH_TOKEN), env.SIGNAL_HOST_AUTH_TOKEN), false);
});

test("fails closed when a role secret is missing or unknown", () => {
  assert.equal(isAuthorized(bearerRequest("host-secret"), ""), false);
});

test("accepts query tokens only when explicitly enabled", () => {
  const request = new Request("https://signal.example/ws?token=controller-secret");

  assert.equal(isAuthorized(request, env.SIGNAL_CONTROLLER_AUTH_TOKEN, true), true);
  assert.equal(isAuthorized(request, env.SIGNAL_CONTROLLER_AUTH_TOKEN), false);
  assert.equal(isAuthorized(request, env.SIGNAL_HOST_AUTH_TOKEN, true), false);
});

test("generates unique secrets and verifies stored hashes", async () => {
  const firstSecret = generateSecret();
  const secondSecret = generateSecret();
  const firstHash = await hashSecret(firstSecret);

  assert.equal(firstSecret.length, 43);
  assert.notEqual(firstSecret, secondSecret);
  assert.equal(await matchesSecret(firstSecret, firstHash), true);
  assert.equal(await matchesSecret(secondSecret, firstHash), false);
  assert.equal(await matchesSecret(firstSecret, ""), false);
});