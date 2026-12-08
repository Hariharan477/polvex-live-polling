import { useCallback, useEffect, useState } from 'react';
import { ProtectedRoute } from '@/components/auth/ProtectedRoute';
import { AppShell } from '@/components/layout';
import { AuthProvider } from '@/context/AuthContext';
import { useAuth } from '@/hooks/useAuth';
import { useBackendHealth } from '@/hooks/useBackendHealth';
import { DashboardShellPage } from '@/pages/DashboardShellPage';
import { LoginPage } from '@/pages/LoginPage';
import { SignupPage } from '@/pages/SignupPage';
import type { AppRoute } from '@/types/auth';
import type { NavItem, WorkspaceSectionId } from '@/types/navigation';

const NAV_ITEMS: readonly NavItem[] = [
  {
    id: 'overview',
    label: 'Overview',
    description: 'Platform shell and architecture readiness',
  },
  {
    id: 'presenter',
    label: 'Presenter Studio',
    description: 'Poll authoring and session controls',
    badge: 'Shell',
  },
  {
    id: 'audience',
    label: 'Audience View',
    description: 'Participant voting flow',
    badge: 'Shell',
  },
  {
    id: 'diagnostics',
    label: 'API Diagnostics',
    description: 'Go + Gin health check status',
  },
];

function resolveRouteFromPathname(pathname: string): AppRoute {
  if (pathname === '/signup') {
    return '/signup';
  }
  if (pathname === '/login') {
    return '/login';
  }
  return '/dashboard';
}

function AppContent() {
  const { status, user, logout } = useAuth();
  const health = useBackendHealth();
  const [route, setRoute] = useState<AppRoute>(() =>
    resolveRouteFromPathname(window.location.pathname),
  );
  const [activeSection, setActiveSection] =
    useState<WorkspaceSectionId>('overview');
  const [isLoggingOut, setIsLoggingOut] = useState(false);

  const navigate = useCallback((nextRoute: AppRoute) => {
    setRoute(nextRoute);
    if (window.location.pathname !== nextRoute) {
      window.history.pushState(null, '', nextRoute);
    }
  }, []);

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
    if (status === 'authenticated' && (route === '/login' || route === '/signup')) {
      navigate('/dashboard');
    }
  }, [status, route, navigate]);

  const handleLogout = useCallback(async () => {
    setIsLoggingOut(true);
    try {
      await logout();
      navigate('/login');
    } finally {
      setIsLoggingOut(false);
    }
  }, [logout, navigate]);

  const handleUnauthenticated = useCallback(() => {
    if (route === '/dashboard') {
      navigate('/login');
    }
  }, [route, navigate]);

  if (route === '/login') {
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
          navigate('/signup');
        }}
        onAuthenticated={() => {
          navigate('/dashboard');
        }}
      />
    );
  }

  if (route === '/signup') {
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
          navigate('/login');
        }}
        onAuthenticated={() => {
          navigate('/dashboard');
        }}
      />
    );
  }

  return (
    <ProtectedRoute onUnauthenticated={handleUnauthenticated}>
      <AppShell
        navItems={NAV_ITEMS}
        activeSection={activeSection}
        backendState={health.state}
        user={user}
        isLoggingOut={isLoggingOut}
        onLogout={() => {
          void handleLogout();
        }}
        onSelectSection={setActiveSection}
      >
        <DashboardShellPage
          activeSection={activeSection}
          health={health}
          user={user}
          onNavigate={setActiveSection}
        />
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
