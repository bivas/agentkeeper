import { Alert, Button } from '@mantine/core';

type ErrorStateProps = {
  onRetry: () => void;
};

export function ErrorState({ onRetry }: ErrorStateProps) {
  return (
    <Alert
      color="red"
      title="Failed to load sessions"
      data-testid="sessions-error"
    >
      <Button variant="light" color="red" size="xs" onClick={onRetry}>
        Retry
      </Button>
    </Alert>
  );
}
