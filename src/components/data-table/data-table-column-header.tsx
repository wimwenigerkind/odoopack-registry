import type { Column, RowData } from "@tanstack/react-table"
import { ArrowDown, ArrowUp, ChevronsUpDown } from "lucide-react"
import { Button } from "@/components/ui"
import type { Features } from "@/components/data-table/features"

export function DataTableColumnHeader<TData extends RowData, TValue>({
  column,
  title,
}: {
  column: Column<Features, TData, TValue>
  title: string
}) {
  if (!column.getCanSort()) return title

  const sorted = column.getIsSorted()
  const Icon = sorted === "asc" ? ArrowUp : sorted === "desc" ? ArrowDown : ChevronsUpDown

  return (
    <Button variant="ghost" size="sm" className="-ml-2.5" onClick={() => column.toggleSorting()}>
      {title}
      <Icon className="size-3.5 text-muted-foreground" />
    </Button>
  )
}
