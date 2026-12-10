import { useEffect } from "react";
import type { ReactNode } from "react";
import { useAuthStore } from "./authStore";

interface AuthSessionProviderProps {
    children: ReactNode;
}

export default function AuthSessionProvider({ children }: AuthSessionProviderProps) {
    const validateSession = useAuthStore((state) => state.validateSession);

    useEffect(() => {
        void validateSession();
    }, [validateSession]);

    return children;
}