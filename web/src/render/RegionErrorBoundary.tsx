import { Component, type ErrorInfo, type ReactNode } from 'react'
import { Alert } from '@mantine/core'

interface Props { id: string; children: ReactNode }
interface State { error: Error | null }

/** Contains a region's render error (e.g. an invalid json_form schema) to an error box instead of blanking the page. */
export class RegionErrorBoundary extends Component<Props, State> {
  state: State = { error: null }

  static getDerivedStateFromError(error: unknown): State {
    return { error: error instanceof Error ? error : new Error(String(error)) }
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error(`Region ${this.props.id} failed to render`, error, info.componentStack)
  }

  render() {
    if (!this.state.error) return this.props.children
    return (
      <Alert color="red" title="Region error" role="alert">
        Region {this.props.id} could not be displayed: {this.state.error.message}
      </Alert>
    )
  }
}
