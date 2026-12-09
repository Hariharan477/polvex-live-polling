import { useCallback, useEffect, useState } from 'react';
import { ProtectedRoute } from '@/components/auth/ProtectedRoute';
import { AppShell } from '@/components/layout';
import { AuthProvider } from '@/context/AuthContext';
import { useAuth } from '@/hooks/useAuth';
import { CreatePollPage } from '@/pages/CreatePollPage';
import { DashboardShellPage } from '@/pages/DashboardShellPage';
import { LoginPage } from '@/pages/LoginPage';
import { MyPollsPage } from '@/pages/MyPollsPage';
import { PollDetailsPage } from '@/pages/PollDetailsPage';
import { PollOwnerResultsPage } from '@/pages/PollOwnerResultsPage';
import { PublicPollPage } from '@/pages/PublicPollPage';
import { SignupPage } from '@/pages/SignupPage';
import type { AppRoute } from '@/types/auth';
import type { NavItem, WorkspaceSectionId } from '@/types/navigation';

const NAV_ITEMS: readonly NavItem[] = [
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
  const ownerResultsMatch = /^\/polls\/([^/]+)\/results$/.exec(pathname);
  if (ownerResultsMatch?.[1]) {
    const pollId = decodeURIComponent(ownerResultsMatch[1]);
    if (pollId) {
      return { name: 'poll-results', pollId };
    }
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
    case 'poll-results':
      return `/polls/${encodeURIComponent(route.pollId)}/results`;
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
    case 'poll-results':
      return 'poll-results';
    case 'dashboard':
      return 'overview';
    default:
      return 'polls';
  }
}

function AppContent() {
  const { status, user, isAuthenticated, logout } = useAuth();
  const [route, setRoute] = useState<AppRoute>(() =>
    resolveRouteFromPathname(window.location.pathname),
  );
  const [isLoggingOut, setIsLoggingOut] = useState(false);
  const [pollsFlashMessage, setPollsFlashMessage] = useState<string | null>(
    null,
  );

  const navigate = useCallback((nextRoute: AppRoute) => {
    setRoute(nextRoute);
    const targetPath = routeToPath(nextRoute);
    if (window.location.pathname !== targetPath) {
      window.history.pushState(null, '', targetPath);
    }
  }, []);

  useEffect(() => {
    if (route.name !== 'polls') {
      setPollsFlashMessage(null);
    }
  }, [route.name]);

  useEffect(() => {
    const handlePopState = () => {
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
      switch (section) {
        case 'polls':
        case 'poll-details':
        case 'poll-results':
          navigate({ name: 'polls' });
          break;
        case 'create-poll':
          navigate({ name: 'create-poll' });
          break;
        case 'overview':
          navigate({ name: 'dashboard' });
          break;
      }
    },
    [navigate],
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

  const activeSection: WorkspaceSectionId = routeToSection(route);

  return (
    <ProtectedRoute onUnauthenticated={handleUnauthenticated}>
      <AppShell
        navItems={NAV_ITEMS}
        activeSection={activeSection}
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
              // Keep the user on CreatePollPage so they can copy the share link or view the published poll.
            }}
            onViewDetails={(pollId) => {
              navigate({ name: 'poll-details', pollId });
            }}
            onViewResults={(pollId) => {
              navigate({ name: 'poll-results', pollId });
            }}
            onOpenPublicShare={(shareId) => {
              navigate({ name: 'public-share', shareId });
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
            onViewResults={(pollId) => {
              navigate({ name: 'poll-results', pollId });
            }}
            onOpenPublicShare={(shareId) => {
              navigate({ name: 'public-share', shareId });
            }}
            flashMessage={pollsFlashMessage}
            onDismissFlash={() => {
              setPollsFlashMessage(null);
            }}
          />
        )}

        {route.name === 'poll-details' && (
          <PollDetailsPage
            pollId={route.pollId}
            onBack={() => {
              navigate({ name: 'polls' });
            }}
            onViewResults={(pollId) => {
              navigate({ name: 'poll-results', pollId });
            }}
            onOpenPublicShare={(shareId) => {
              navigate({ name: 'public-share', shareId });
            }}
            onDeleted={(message) => {
              setPollsFlashMessage(message);
              navigate({ name: 'polls' });
            }}
          />
        )}

        {route.name === 'poll-results' && (
          <PollOwnerResultsPage
            pollId={route.pollId}
            onBackToPolls={() => {
              navigate({ name: 'polls' });
            }}
            onOpenDetails={(pollId) => {
              navigate({ name: 'poll-details', pollId });
            }}
          />
        )}

        {route.name === 'dashboard' && (
          <DashboardShellPage
            user={user}
            onNavigate={handleSelectSection}
            onSelectPoll={(pollId) => {
              navigate({ name: 'poll-details', pollId });
            }}
            onViewResults={(pollId) => {
              navigate({ name: 'poll-results', pollId });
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
