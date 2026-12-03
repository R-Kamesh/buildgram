import "@fontsource-variable/bricolage-grotesque/standard.css";
import "@fontsource-variable/instrument-sans/standard.css";
import "./index.css";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { StrictMode, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { createBrowserRouter, Navigate, RouterProvider, useLocation } from "react-router";
import { Shell } from "./components/Shell";
import { ToastProvider } from "./components/Toasts";
import { ApiError } from "./lib/api";
import { AuthProvider, useAuth } from "./lib/auth";
import { Create } from "./pages/Create";
import { EditProfile } from "./pages/EditProfile";
import { Explore } from "./pages/Explore";
import { Feed } from "./pages/Feed";
import { NotFound } from "./pages/NotFound";
import { Notifications } from "./pages/Notifications";
import { PostPage } from "./pages/PostPage";
import { Profile } from "./pages/Profile";
import { Welcome } from "./pages/Welcome";

const qc = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 20_000,
      refetchOnWindowFocus: false,
      retry: (n, e) => !(e instanceof ApiError && e.status < 500) && n < 2,
    },
  },
});

function Boot({ children }: { children: ReactNode }) {
  const { ready } = useAuth();
  if (!ready)
    return (
      <div className="grid min-h-dvh place-items-center" aria-busy>
        <span className="wordmark text-[34px] text-ink/25">buildgram</span>
      </div>
    );
  return children;
}

function Private({ children }: { children: ReactNode }) {
  const { user } = useAuth();
  const loc = useLocation();
  return user ? children : <Navigate to="/login" replace state={{ from: loc.pathname }} />;
}

function Home() {
  const { user } = useAuth();
  return user ? <Feed /> : <Navigate to="/login" replace />;
}

const router = createBrowserRouter([
  { path: "/login", element: <Welcome mode="login" /> },
  { path: "/register", element: <Welcome mode="register" /> },
  {
    element: <Shell />,
    children: [
      { index: true, element: <Home /> },
      { path: "explore", element: <Explore /> },
      { path: "new", element: <Private><Create /></Private> },
      { path: "notifications", element: <Private><Notifications /></Private> },
      { path: "settings/profile", element: <Private><EditProfile /></Private> },
      { path: "p/:id", element: <PostPage /> },
      { path: ":username", element: <Profile /> },
      { path: "*", element: <NotFound /> },
    ],
  },
]);

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <QueryClientProvider client={qc}>
      <ToastProvider>
        <AuthProvider>
          <Boot>
            <RouterProvider router={router} />
          </Boot>
        </AuthProvider>
      </ToastProvider>
    </QueryClientProvider>
  </StrictMode>,
);
