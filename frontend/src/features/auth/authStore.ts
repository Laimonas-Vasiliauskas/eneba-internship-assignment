import { create } from "zustand";
import { createJSONStorage, persist } from "zustand/middleware";
import { ApiError, getCurrentUser, loginUser } from "../../services/api";
import type { AuthUser } from "../../services/api";

type SessionStatus = "checking" | "authenticated" | "unauthenticated" | "unavailable";

interface AuthState {
    user: AuthUser | null;
    accessToken: string | null;
    status: SessionStatus;
    sessionError: string | null;
    login: (email: string, password: string) => Promise<void>;
    logout: () => void;
    validateSession: () => Promise<void>;
}

export const useAuthStore = create<AuthState>()(
    persist(
        (set, get) => ({
            user: null,
            accessToken: null,
            status: "checking",
            sessionError: null,
            login: async (email, password) => {
                const session = await loginUser(email, password);
                set({
                    user: { id: session.id, email: session.email },
                    accessToken: session.access_token,
                    status: "authenticated",
                    sessionError: null,
                });
            },
            logout: () => set({
                user: null,
                accessToken: null,
                status: "unauthenticated",
                sessionError: null,
            }),
            validateSession: async () => {
                const accessToken = get().accessToken;
                if (!accessToken) {
                    set({ user: null, status: "unauthenticated", sessionError: null });
                    return;
                }

                set({ status: "checking", sessionError: null });
                try {
                    const user = await getCurrentUser(accessToken);
                    if (get().accessToken !== accessToken) return;
                    set({ user, status: "authenticated", sessionError: null });
                } catch (error) {
                    if (get().accessToken !== accessToken) return;
                    if (error instanceof ApiError && error.status === 401) {
                        set({
                            user: null,
                            accessToken: null,
                            status: "unauthenticated",
                            sessionError: null,
                        });
                        return;
                    }

                    set({
                        status: "unavailable",
                        sessionError: "Your session could not be verified. Please try again.",
                    });
                }
            },
        }),
        {
            name: "marketplace-auth",
            storage: createJSONStorage(() => sessionStorage),
            partialize: (state) => ({ user: state.user, accessToken: state.accessToken }),
        },
    ),
);