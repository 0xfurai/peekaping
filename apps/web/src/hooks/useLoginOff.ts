import { useAuthConfig } from "@/hooks/useAuthConfig";

// Whether the install runs without a login page (DISABLE_AUTH): everyone who opens it acts as its
// one user, so the app hides what is about accounts and other people. The server refuses those too.
export const useLoginOff = (): boolean => useAuthConfig().config?.loginOff === true;
