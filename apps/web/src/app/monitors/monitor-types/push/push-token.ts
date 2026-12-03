export const PUSH_TOKEN_LENGTH = 24;

const ALPHABET = "0123456789abcdefghijklmnopqrstuvwxyz";
// The largest multiple of the alphabet size that fits in a byte (7 * 36). A byte at or above it
// is discarded: taking `% 36` of it would make the first characters of the alphabet likelier.
const UNBIASED_LIMIT = 252;

// A push token is the secret part of the push URL, so its characters come from
// crypto.getRandomValues, by rejection sampling over the 36-character alphabet.
export const generatePushToken = (): string => {
  let token = "";
  while (token.length < PUSH_TOKEN_LENGTH) {
    for (const byte of crypto.getRandomValues(new Uint8Array(PUSH_TOKEN_LENGTH))) {
      if (byte < UNBIASED_LIMIT && token.length < PUSH_TOKEN_LENGTH) {
        token += ALPHABET[byte % ALPHABET.length];
      }
    }
  }
  return token;
};
