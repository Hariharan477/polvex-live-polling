import { useState } from 'react';
import type { SubmitEvent } from 'react';
import { GoogleSignInButton } from '@/components/auth/GoogleSignInButton';
import { Button, FormField } from '@/components/ui';
import { useAuth } from '@/hooks/useAuth';
import { ApiError } from '@/services/apiClient';
import './AuthPages.css';

export interface SignupPageProps {
  readonly onSwitchToLogin: () => void;
  readonly onAuthenticated: () => void;
}

interface SignupFieldErrors {
  readonly fullName?: string;
  readonly email?: string;
  readonly password?: string;
  readonly confirmPassword?: string;
}

const EMAIL_PATTERN = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
const HAS_LETTER_AND_DIGIT = /^(?=.*[A-Za-z])(?=.*\d).+$/;

function validateSignup(
  fullName: string,
  email: string,
  password: string,
  confirmPassword: string,
): SignupFieldErrors {
  const errors: {
    fullName?: string;
    email?: string;
    password?: string;
    confirmPassword?: string;
  } = {};

  const trimmedName = fullName.trim();
  if (trimmedName.length < 2 || trimmedName.length > 80) {
    errors.fullName = 'Full name must be between 2 and 80 characters';
  }

  const trimmedEmail = email.trim();
  if (!trimmedEmail) {
    errors.email = 'Email address is required';
  } else if (!EMAIL_PATTERN.test(trimmedEmail)) {
    errors.email = 'Enter a valid email address';
  }

  if (password.length < 8) {
    errors.password = 'Password must be at least 8 characters long';
  } else if (!HAS_LETTER_AND_DIGIT.test(password)) {
    errors.password = 'Password must include at least one letter and one number';
  }

  if (!confirmPassword) {
    errors.confirmPassword = 'Please confirm your password';
  } else if (password !== confirmPassword) {
    errors.confirmPassword = 'Passwords do not match';
  }

  return errors;
}

export function SignupPage({
  onSwitchToLogin,
  onAuthenticated,
}: SignupPageProps) {
  const { register } = useAuth();
  const [fullName, setFullName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [fieldErrors, setFieldErrors] = useState<SignupFieldErrors>({});
  const [serverError, setServerError] = useState<string | null>(null);
  const [isSubmitting, setIsSubmitting] = useState(false);

  async function handleSubmit(event: SubmitEvent<HTMLFormElement>): Promise<void> {
    event.preventDefault();
    setServerError(null);

    const validation = validateSignup(
      fullName,
      email,
      password,
      confirmPassword,
    );
    setFieldErrors(validation);
    if (
      validation.fullName ||
      validation.email ||
      validation.password ||
      validation.confirmPassword
    ) {
      return;
    }

    setIsSubmitting(true);
    try {
      await register({
        fullName: fullName.trim(),
        email: email.trim(),
        password,
      });
      onAuthenticated();
    } catch (err: unknown) {
      if (err instanceof ApiError) {
        if (err.code === 'csrf_invalid') {
          setServerError(
            'Security verification expired. Please try again with cookies enabled.',
          );
        } else {
          setServerError(err.message);
        }
      } else {
        setServerError('Unable to create account right now. Please try again.');
      }
    } finally {
      setIsSubmitting(false);
    }
  }

  return (
    <main className="polvex-auth-layout">
      <div className="polvex-auth-wrapper">
        <section className="polvex-auth-showcase" aria-label="POLVEX overview">
          <div>
            <div className="polvex-auth-brand">
              <img
                src="/assets/branding/polvex-icon.png"
                alt=""
                className="polvex-auth-brand__logo"
                aria-hidden="true"
              />
              <span className="polvex-auth-brand__name">POLVEX</span>
            </div>

            <h1
              className="polvex-auth-showcase__title"
              style={{ marginTop: 'var(--space-6)' }}
            >
              Your voice matters.
            </h1>

            <p className="polvex-auth-showcase__copy">
              Launch interactive polls in seconds and collect instant responses
              with zero registration friction for your audience.
            </p>
          </div>

          <div className="polvex-auth-preview-widget" aria-hidden="true">
            <div className="polvex-auth-preview-widget__label">
              Poll results
            </div>
            <div className="polvex-auth-preview-bars">
              <div className="polvex-auth-preview-bar">
                <div
                  className="polvex-auth-preview-bar__fill"
                  style={{ width: '78%' }}
                />
              </div>
              <div className="polvex-auth-preview-bar">
                <div
                  className="polvex-auth-preview-bar__fill"
                  style={{ width: '48%', opacity: 0.72 }}
                />
              </div>
              <div className="polvex-auth-preview-bar">
                <div
                  className="polvex-auth-preview-bar__fill"
                  style={{ width: '28%', opacity: 0.48 }}
                />
              </div>
            </div>
            <div className="polvex-auth-preview-widget__caption">
              Watch votes update live
            </div>
          </div>

          <ul className="polvex-auth-highlights">
            <li className="polvex-auth-highlights__item">
              <span className="polvex-auth-highlights__bullet" aria-hidden="true">
                1
              </span>
              <span>Create polls in seconds.</span>
            </li>
            <li className="polvex-auth-highlights__item">
              <span className="polvex-auth-highlights__bullet" aria-hidden="true">
                2
              </span>
              <span>Share polls with anyone.</span>
            </li>
            <li className="polvex-auth-highlights__item">
              <span className="polvex-auth-highlights__bullet" aria-hidden="true">
                3
              </span>
              <span>Watch votes update live.</span>
            </li>
          </ul>
        </section>

        <section
          className="polvex-auth-card"
          aria-labelledby="polvex-signup-heading"
        >
          <div className="polvex-auth-card__mobile-brand">
            <img
              src="/assets/branding/polvex-icon.png"
              alt=""
              className="polvex-auth-brand__logo"
              aria-hidden="true"
            />
            <span className="polvex-auth-brand__name">POLVEX</span>
          </div>

          <header className="polvex-auth-card__header">
            <h2 id="polvex-signup-heading" className="polvex-auth-card__title">
              Create your account
            </h2>
            <p className="polvex-auth-card__subtitle">
              Start building real-time polling sessions with POLVEX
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
              label="Full name"
              type="text"
              name="fullName"
              autoComplete="name"
              placeholder="Ada Lovelace"
              value={fullName}
              error={fieldErrors.fullName}
              disabled={isSubmitting}
              onChange={(e) => {
                setFullName(e.target.value);
                if (serverError) {
                  setServerError(null);
                }
                if (fieldErrors.fullName) {
                  setFieldErrors((prev) => ({ ...prev, fullName: undefined }));
                }
              }}
            />

            <FormField
              label="Email address"
              type="email"
              name="email"
              autoComplete="email"
              placeholder="ada@organization.com"
              value={email}
              error={fieldErrors.email}
              disabled={isSubmitting}
              onChange={(e) => {
                setEmail(e.target.value);
                if (serverError) {
                  setServerError(null);
                }
                if (fieldErrors.email) {
                  setFieldErrors((prev) => ({ ...prev, email: undefined }));
                }
              }}
            />

            <FormField
              label="Password"
              type="password"
              name="password"
              autoComplete="new-password"
              hint="8+ chars, letter & number"
              placeholder="Create a strong password"
              value={password}
              error={fieldErrors.password}
              disabled={isSubmitting}
              allowPasswordToggle
              onChange={(e) => {
                setPassword(e.target.value);
                if (serverError) {
                  setServerError(null);
                }
                if (fieldErrors.password) {
                  setFieldErrors((prev) => ({ ...prev, password: undefined }));
                }
              }}
            />

            <FormField
              label="Confirm password"
              type="password"
              name="confirmPassword"
              autoComplete="new-password"
              placeholder="Re-enter your password"
              value={confirmPassword}
              error={fieldErrors.confirmPassword}
              disabled={isSubmitting}
              allowPasswordToggle
              onChange={(e) => {
                setConfirmPassword(e.target.value);
                if (serverError) {
                  setServerError(null);
                }
                if (fieldErrors.confirmPassword) {
                  setFieldErrors((prev) => ({
                    ...prev,
                    confirmPassword: undefined,
                  }));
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
              {isSubmitting ? 'Creating account...' : 'Create account'}
            </Button>
          </form>

          <div className="polvex-auth-divider" aria-hidden="true">
            <span>or</span>
          </div>

          <GoogleSignInButton
            disabled={isSubmitting}
            onStart={() => {
              setServerError(null);
            }}
            onSuccess={onAuthenticated}
            onError={(message) => {
              setServerError(message);
            }}
          />

          <footer className="polvex-auth-card__footer">
            Already have an account?{' '}
            <button
              type="button"
              className="polvex-auth-link"
              onClick={onSwitchToLogin}
            >
              Sign in
            </button>
          </footer>
        </section>
      </div>
    </main>
  );
}
