import { useState } from 'react';
import type { SubmitEvent } from 'react';
import { GoogleSignInButton } from '@/components/auth/GoogleSignInButton';
import { Badge, Button, FormField } from '@/components/ui';
import { useAuth } from '@/hooks/useAuth';
import { ApiError } from '@/services/apiClient';
import './AuthPages.css';

export interface LoginPageProps {
  readonly onSwitchToSignup: () => void;
  readonly onAuthenticated: () => void;
}

interface LoginFieldErrors {
  readonly email?: string;
  readonly password?: string;
}

const EMAIL_PATTERN = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

function validateLogin(email: string, password: string): LoginFieldErrors {
  const errors: { email?: string; password?: string } = {};
  const trimmedEmail = email.trim();

  if (!trimmedEmail) {
    errors.email = 'Email address is required';
  } else if (!EMAIL_PATTERN.test(trimmedEmail)) {
    errors.email = 'Enter a valid email address';
  }

  if (!password) {
    errors.password = 'Password is required';
  }

  return errors;
}

export function LoginPage({
  onSwitchToSignup,
  onAuthenticated,
}: LoginPageProps) {
  const { login } = useAuth();
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [fieldErrors, setFieldErrors] = useState<LoginFieldErrors>({});
  const [serverError, setServerError] = useState<string | null>(null);
  const [isSubmitting, setIsSubmitting] = useState(false);

  async function handleSubmit(event: SubmitEvent<HTMLFormElement>): Promise<void> {
    event.preventDefault();
    setServerError(null);

    const validation = validateLogin(email, password);
    setFieldErrors(validation);
    if (validation.email || validation.password) {
      return;
    }

    setIsSubmitting(true);
    try {
      await login({
        email: email.trim(),
        password,
      });
      onAuthenticated();
    } catch (err: unknown) {
      if (err instanceof ApiError) {
        setServerError(err.message);
      } else {
        setServerError('Unable to sign in right now. Please try again.');
      }
    } finally {
      setIsSubmitting(false);
    }
  }

  return (
    <main className="polvex-auth-layout">
      <div className="polvex-auth-wrapper">
        <section className="polvex-auth-showcase" aria-label="POLVEX overview">
          <div className="polvex-auth-brand">
            <span className="polvex-auth-brand__logo" aria-hidden="true">
              PX
            </span>
            <span className="polvex-auth-brand__name">POLVEX</span>
          </div>

          <div>
            <Badge tone="accent">Real-Time Audience Polling</Badge>
          </div>

          <h1 className="polvex-auth-showcase__title">
            Engage every room with sub-second live polls.
          </h1>

          <p className="polvex-auth-showcase__copy">
            Sign in to your POLVEX presenter workspace to manage live sessions,
            inspect system diagnostics, and prepare real-time audience events.
          </p>

          <ul className="polvex-auth-highlights">
            <li className="polvex-auth-highlights__item">
              <span className="polvex-auth-highlights__bullet" aria-hidden="true">
                01
              </span>
              <span>
                HttpOnly JWT session cookies backed by MongoDB user storage
              </span>
            </li>
            <li className="polvex-auth-highlights__item">
              <span className="polvex-auth-highlights__bullet" aria-hidden="true">
                02
              </span>
              <span>
                Strict origin verification and CSRF protection on mutations
              </span>
            </li>
          </ul>
        </section>

        <section
          className="polvex-auth-card"
          aria-labelledby="polvex-login-heading"
        >
          <div className="polvex-auth-card__mobile-brand">
            <span className="polvex-auth-brand__logo" aria-hidden="true">
              PX
            </span>
            <span className="polvex-auth-brand__name">POLVEX</span>
          </div>

          <header className="polvex-auth-card__header">
            <h2 id="polvex-login-heading" className="polvex-auth-card__title">
              Welcome back
            </h2>
            <p className="polvex-auth-card__subtitle">
              Sign in with your POLVEX account credentials
            </p>
          </header>

          <form
            className="polvex-auth-form"
            noValidate
            onSubmit={(e) => {
              void handleSubmit(e);
            }}
          >
            {serverError && (
              <div className="polvex-auth-alert" role="alert">
                {serverError}
              </div>
            )}

            <FormField
              label="Email address"
              type="email"
              name="email"
              autoComplete="email"
              placeholder="you@organization.com"
              value={email}
              error={fieldErrors.email}
              disabled={isSubmitting}
              onChange={(e) => {
                setEmail(e.target.value);
                if (fieldErrors.email) {
                  setFieldErrors((prev) => ({ ...prev, email: undefined }));
                }
              }}
            />

            <FormField
              label="Password"
              type="password"
              name="password"
              autoComplete="current-password"
              placeholder="Enter your password"
              value={password}
              error={fieldErrors.password}
              disabled={isSubmitting}
              allowPasswordToggle
              onChange={(e) => {
                setPassword(e.target.value);
                if (fieldErrors.password) {
                  setFieldErrors((prev) => ({ ...prev, password: undefined }));
                }
              }}
            />

            <Button
              type="submit"
              variant="primary"
              size="lg"
              className="polvex-auth-submit"
              disabled={isSubmitting}
            >
              {isSubmitting ? 'Signing in...' : 'Sign in'}
            </Button>
          </form>

          <div className="polvex-auth-divider" aria-hidden="true">
            <span>or</span>
          </div>

          <GoogleSignInButton
            disabled={isSubmitting}
            onSuccess={onAuthenticated}
            onError={(message) => {
              setServerError(message);
            }}
          />

          <footer className="polvex-auth-card__footer">
            New to POLVEX?{' '}
            <button
              type="button"
              className="polvex-auth-link"
              onClick={onSwitchToSignup}
            >
              Create an account
            </button>
          </footer>
        </section>
      </div>
    </main>
  );
}
