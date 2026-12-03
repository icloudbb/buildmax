import { FilesExplorer } from "../features/files"

interface FilesPanelProps {
  spaceId: string
  folder?: string
  className?: string
}

export function FilesPanel({ spaceId, folder, className }: FilesPanelProps) {
  return <FilesExplorer spaceId={spaceId} folder={folder} className={className} />
}
