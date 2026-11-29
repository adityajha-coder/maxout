import { Component } from 'react';
import { Button } from '@/components/ui/button';

/** One line and one button. Also used as the router's `errorElement`. */
export function ErrorFallback() {
  return (
    <div
      role="alert"
      className="flex min-h-64 flex-1 flex-col items-center justify-center gap-4 p-6"
    >
      <p className="text-sm">Something went wrong</p>
      <Button onClick={() => window.location.reload()}>Reload</Button>
    </div>
  );
}

export class ErrorBoundary extends Component {
  state = { hasError: false };

  static getDerivedStateFromError() {
    return { hasError: true };
  }

  componentDidCatch(error, info) {
    console.error(error, info.componentStack);
  }

  render() {
    return this.state.hasError ? <ErrorFallback /> : this.props.children;
  }
}
