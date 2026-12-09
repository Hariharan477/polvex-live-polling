import { useCallback, useEffect, useState } from 'react';
import { ProtectedRoute } from '@/components/auth/ProtectedRoute';
import { AppShell } from '@/components/layout';
import { AuthProvider } from '@/context/AuthContext';
import { useAuth } from '@/hooks/useAuth';
import { useBackendHealth } from '@/hooks/useBackendHealth';
import { CreatePollPage } from '@/pages/CreatePollPage';
import { DashboardShellPage } from '@/pages/DashboardShellPage';
import { LoginPage } from '@/pages/LoginPage';
import { MyPollsPage } from '@/pages/MyPollsPage';
import { PollDetailsPage } from '@/pages/PollDetailsPage';
import { PublicPollPage } from '@/pages/PublicPollPage';
import { SignupPage } from '@/pages/SignupPage';
import type { AppRoute } from '@/types/auth';
import type { NavItem, WorkspaceSectionId } from '@/types/navigation';
import { getAppEnvironment } from '@/utils/env';

const BASE_NAV_ITEMS: readonly NavItem[] = [
  {
    id: 'overview',
    label: 'Dashboard',
    description: 'Workspace summary and recent polls',
  },
  {
    id: 'polls',
    label: 'My Polls',
    description: 'Manage and share your polls',
  },
  {
    id: 'create-poll',
    label: 'Create Poll',
    description: 'Author a new audience poll',
  },
];

const DIAGNOSTICS_NAV_ITEM: NavItem = {
  id: 'diagnostics',
  label: 'Service Diagnostics',
  description: 'Authorized health diagnostics',
};

function resolveRouteFromPathname(pathname: string): AppRoute {
  if (pathname === '/signup') {
    return { name: 'signup' };
  }
  if (pathname === '/login') {
    return { name: 'login' };
  }
  if (pathname === '/dashboard' || pathname === '/') {
    return { name: 'dashboard' };
  }
  if (pathname === '/polls/new') {
    return { name: 'create-poll' };
  }
  if (pathname === '/polls') {
    return { name: 'polls' };
  }
  if (pathname.startsWith('/polls/')) {
    const pollId = decodeURIComponent(pathname.slice('/polls/'.length));
    if (pollId) {
      return { name: 'poll-details', pollId };
    }
  }
  if (pathname.startsWith('/share/')) {
    const shareId = decodeURIComponent(pathname.slice('/share/'.length));
    if (shareId) {
      return { name: 'public-share', shareId };
    }
  }
  return { name: 'dashboard' };
}

function routeToPath(route: AppRoute): string {
  switch (route.name) {
    case 'login':
      return '/login';
    case 'signup':
      return '/signup';
    case 'dashboard':
      return '/dashboard';
    case 'polls':
      return '/polls';
    case 'create-poll':
      return '/polls/new';
    case 'poll-details':
      return `/polls/${encodeURIComponent(route.pollId)}`;
    case 'public-share':
      return `/share/${encodeURIComponent(route.shareId)}`;
  }
}

function routeToSection(route: AppRoute): WorkspaceSectionId {
  switch (route.name) {
    case 'create-poll':
      return 'create-poll';
    case 'poll-details':
      return 'poll-details';
    case 'dashboard':
      return 'overview';
    default:
      return 'polls';
  }
}

function AppContent() {
  const { diagnosticsEnabled } = getAppEnvironment();
  const { status, user, isAuthenticated, logout } = useAuth();
  const health = useBackendHealth();
  const navItems = diagnosticsEnabled
    ? [...BASE_NAV_ITEMS, DIAGNOSTICS_NAV_ITEM]
    : BASE_NAV_ITEMS;
  const [route, setRoute] = useState<AppRoute>(() =>
    resolveRouteFromPathname(window.location.pathname),
  );
  const [diagnosticsMode, setDiagnosticsMode] = useState(false);
  const [isLoggingOut, setIsLoggingOut] = useState(false);

  const navigate = useCallback((nextRoute: AppRoute) => {
    setDiagnosticsMode(false);
    setRoute(nextRoute);
    const targetPath = routeToPath(nextRoute);
    if (window.location.pathname !== targetPath) {
      window.history.pushState(null, '', targetPath);
    }
  }, []);

  useEffect(() => {
    const handlePopState = () => {
      setDiagnosticsMode(false);
      setRoute(resolveRouteFromPathname(window.location.pathname));
    };
    window.addEventListener('popstate', handlePopState);
    return () => {
      window.removeEventListener('popstate', handlePopState);
    };
  }, []);

  useEffect(() => {
    if (
      status === 'authenticated' &&
      (route.name === 'login' || route.name === 'signup')
    ) {
      navigate({ name: 'dashboard' });
    }
  }, [status, route.name, navigate]);

  const handleLogout = useCallback(async () => {
    setIsLoggingOut(true);
    try {
      await logout();
      navigate({ name: 'login' });
    } finally {
      setIsLoggingOut(false);
    }
  }, [logout, navigate]);

  const handleUnauthenticated = useCallback(() => {
    if (
      route.name !== 'login' &&
      route.name !== 'signup' &&
      route.name !== 'public-share'
    ) {
      navigate({ name: 'login' });
    }
  }, [route.name, navigate]);

  const handleSelectSection = useCallback(
    (section: WorkspaceSectionId) => {
      if (section === 'diagnostics' && diagnosticsEnabled) {
        setDiagnosticsMode(true);
        if (route.name !== 'dashboard') {
          setRoute({ name: 'dashboard' });
          if (window.location.pathname !== '/dashboard') {
            window.history.pushState(null, '', '/dashboard');
          }
        }
        return;
      }

      setDiagnosticsMode(false);
      switch (section) {
        case 'polls':
          navigate({ name: 'polls' });
          break;
        case 'create-poll':
          navigate({ name: 'create-poll' });
          break;
        case 'overview':
        case 'diagnostics':
          navigate({ name: 'dashboard' });
          break;
        case 'poll-details':
          navigate({ name: 'polls' });
          break;
      }
    },
    [diagnosticsEnabled, navigate, route.name],
  );

  // Public shared poll route is accessible without authentication.
  if (route.name === 'public-share') {
    return (
      <PublicPollPage
        shareId={route.shareId}
        onGoHome={() => {
          navigate(isAuthenticated ? { name: 'dashboard' } : { name: 'login' });
        }}
      />
    );
  }

  if (route.name === 'login') {
    if (status === 'loading') {
      return (
        <div className="polvex-auth-loading" role="status" aria-live="polite">
          <div className="polvex-auth-loading__card">
            <span className="polvex-auth-loading__spinner" aria-hidden="true" />
            <p>Checking active session...</p>
          </div>
        </div>
      );
    }
    return (
      <LoginPage
        onSwitchToSignup={() => {
          navigate({ name: 'signup' });
        }}
        onAuthenticated={() => {
          navigate({ name: 'dashboard' });
        }}
      />
    );
  }

  if (route.name === 'signup') {
    if (status === 'loading') {
      return (
        <div className="polvex-auth-loading" role="status" aria-live="polite">
          <div className="polvex-auth-loading__card">
            <span className="polvex-auth-loading__spinner" aria-hidden="true" />
            <p>Checking active session...</p>
          </div>
        </div>
      );
    }
    return (
      <SignupPage
        onSwitchToLogin={() => {
          navigate({ name: 'login' });
        }}
        onAuthenticated={() => {
          navigate({ name: 'dashboard' });
        }}
      />
    );
  }

  const activeSection: WorkspaceSectionId =
    diagnosticsMode && diagnosticsEnabled
      ? 'diagnostics'
      : routeToSection(route);

  return (
    <ProtectedRoute onUnauthenticated={handleUnauthenticated}>
      <AppShell
        navItems={navItems}
        activeSection={activeSection}
        backendState={health.state}
        user={user}
        isLoggingOut={isLoggingOut}
        onLogout={() => {
          void handleLogout();
        }}
        onSelectSection={handleSelectSection}
      >
        {route.name === 'create-poll' && (
          <CreatePollPage
            onCancel={() => {
              navigate({ name: 'polls' });
            }}
            onCreated={() => {
              // Keep the user on CreatePollPage so they can copy the share link or inspect details.
            }}
            onViewDetails={(pollId) => {
              navigate({ name: 'poll-details', pollId });
            }}
          />
        )}

        {route.name === 'polls' && (
          <MyPollsPage
            onCreatePoll={() => {
              navigate({ name: 'create-poll' });
            }}
            onSelectPoll={(pollId) => {
              navigate({ name: 'poll-details', pollId });
            }}
            onOpenPublicShare={(shareId) => {
              navigate({ name: 'public-share', shareId });
            }}
          />
        )}

        {route.name === 'poll-details' && (
          <PollDetailsPage
            pollId={route.pollId}
            onBack={() => {
              navigate({ name: 'polls' });
            }}
            onOpenPublicShare={(shareId) => {
              navigate({ name: 'public-share', shareId });
            }}
          />
        )}

        {route.name === 'dashboard' && (
          <DashboardShellPage
            activeSection={activeSection}
            health={health}
            user={user}
            onNavigate={handleSelectSection}
            onSelectPoll={(pollId) => {
              navigate({ name: 'poll-details', pollId });
            }}
            onOpenPublicShare={(shareId) => {
              navigate({ name: 'public-share', shareId });
            }}
          />
        )}
      </AppShell>
    </ProtectedRoute>
  );
}

export function App() {
  return (
    <AuthProvider>
      <AppContent />
    </AuthProvider>
  );
}

export default App;
