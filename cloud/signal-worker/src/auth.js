function constantTimeEqual(left, right) {
  const encoder = new TextEncoder();
  const leftBytes = encoder.encode(left);
  const rightBytes = encoder.encode(right);
  if (leftBytes.byteLength !== rightBytes.byteLength) {
    return false;
  }

  let mismatch = 0;
  for (let index = 0; index < leftBytes.byteLength; index += 1) {
    mismatch |= leftBytes[index] ^ rightBytes[index];
  }
  return mismatch === 0;
}

export function generateSecret() {
  const bytes = crypto.getRandomValues(new Uint8Array(32));
  let binary = "";
  for (const byte of bytes) {
    binary += String.fromCharCode(byte);
  }
  return btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/g, "");
}

export async function hashSecret(secret) {
  const bytes = new TextEncoder().encode(secret);
  const digest = await crypto.subtle.digest("SHA-256", bytes);
  return Array.from(new Uint8Array(digest), (byte) => byte.toString(16).padStart(2, "0")).join("");
}

export async function matchesSecret(secret, expectedHash) {
  if (!secret || !expectedHash) {
    return false;
  }
  return constantTimeEqual(await hashSecret(secret), expectedHash);
}

export function isAuthorized(request, requiredToken, allowQueryToken = false) {
  if (!requiredToken) {
    return false;
  }

  const authHeader = request.headers.get("Authorization") || "";
  if (authHeader.startsWith("Bearer ")) {
    const token = authHeader.slice(7);
    if (constantTimeEqual(token, requiredToken)) {
      return true;
    }
  }

  if (allowQueryToken) {
    const url = new URL(request.url);
    const queryToken = url.searchParams.get("token") || "";
    if (queryToken && constantTimeEqual(queryToken, requiredToken)) {
      return true;
    }
  }

  return false;
}

