const TURN_CREDENTIAL_TTL_SECONDS = 24 * 60 * 60;

export function requestTurnCredentials(env, fetchImpl = globalThis.fetch) {
  const endpoint = `https://rtc.live.cloudflare.com/v1/turn/keys/${env.TURN_KEY_ID}/credentials/generate-ice-servers`;
  return fetchImpl(endpoint, {
    method: "POST",
    headers: {
      Authorization: `Bearer ${env.TURN_KEY_API_TOKEN}`,
      "Content-Type": "application/json",
    },
    body: JSON.stringify({ ttl: TURN_CREDENTIAL_TTL_SECONDS }),
  });
}
