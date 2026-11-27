import { useTable } from "@tanstack/react-table"
import type { ColumnDef, RowData } from "@tanstack/react-table"
import { ChevronLeft, ChevronRight } from "lucide-react"
import {
  Button,
  Skeleton,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui"
import { DataTableSearch } from "@/components/data-table/data-table-search"
import { features } from "@/components/data-table/features"
import type { Features } from "@/components/data-table/features"
import { QueryError } from "@/components/query-error"

const ariaSort = { asc: "ascending", desc: "descending" } as const
const pageSize = 25
// A stable empty list, so a missing one does not count as new data on every render.
const none: never[] = []

type ErrorProps =
  | { error?: undefined; what?: undefined; onRetry?: undefined }
  | { error: Error | null; what: string; onRetry?: () => void }

export function DataTable<TData extends RowData>({
  columns,
  data,
  getRowId,
  isLoading,
  error,
  what,
  onRetry,
  empty,
  noMatch = "No matches.",
  searchPlaceholder,
}: {
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  columns: ColumnDef<Features, TData, any>[]
  data: TData[] | undefined
  getRowId: (row: TData) => string
  isLoading?: boolean
  empty: string
  noMatch?: string
  searchPlaceholder?: string
} & ErrorProps) {
  const table = useTable({
    features,
    columns,
    data: data ?? none,
    getRowId,
    initialState: { pagination: { pageIndex: 0, pageSize } },
  })

  if (error && !data) {
    return <QueryError error={error} what={what} onRetry={onRetry} />
  }

  const span = table.getAllLeafColumns().length
  const rows = table.getRowModel().rows

  return (
    <div className="flex flex-col gap-4">
      {searchPlaceholder && (
        <DataTableSearch
          value={table.state.globalFilter ?? ""}
          onChange={table.setGlobalFilter}
          placeholder={searchPlaceholder}
        />
      )}
      <Table>
        <TableHeader>
          {table.getHeaderGroups().map((group) => (
            <TableRow key={group.id}>
              {group.headers.map((header) => {
                const sorted = header.column.getIsSorted()
                return (
                  <TableHead
                    key={header.id}
                    colSpan={header.colSpan}
                    aria-sort={header.column.getCanSort() ? (sorted ? ariaSort[sorted] : "none") : undefined}
                  >
                    {header.isPlaceholder ? null : <table.FlexRender header={header} />}
                  </TableHead>
                )
              })}
            </TableRow>
          ))}
        </TableHeader>
        <TableBody>
          {isLoading ? (
            Array.from({ length: 5 }, (_, i) => (
              <TableRow key={i}>
                {Array.from({ length: span }, (_, j) => (
                  <TableCell key={j}>
                    <Skeleton className="h-4 w-full max-w-32" />
                  </TableCell>
                ))}
              </TableRow>
            ))
          ) : rows.length === 0 ? (
            <TableRow>
              <TableCell colSpan={span} className="py-16 text-center text-muted-foreground">
                {(data ?? none).length === 0 ? empty : noMatch}
              </TableCell>
            </TableRow>
          ) : (
            rows.map((row) => (
              <TableRow key={row.id}>
                {row.getAllCells().map((cell) => (
                  <TableCell key={cell.id} className={cell.column.columnDef.meta?.className}>
                    <table.FlexRender cell={cell} />
                  </TableCell>
                ))}
              </TableRow>
            ))
          )}
        </TableBody>
      </Table>
      {table.getRowCount() > pageSize && (
        <div className="flex items-center justify-end gap-2">
          <span className="text-sm text-muted-foreground">
            Page {table.state.pagination.pageIndex + 1} of {table.getPageCount()}
          </span>
          <Button
            variant="outline"
            size="icon-sm"
            aria-label="Previous page"
            disabled={!table.getCanPreviousPage()}
            onClick={table.previousPage}
          >
            <ChevronLeft className="size-4" />
          </Button>
          <Button
            variant="outline"
            size="icon-sm"
            aria-label="Next page"
            disabled={!table.getCanNextPage()}
            onClick={table.nextPage}
          >
            <ChevronRight className="size-4" />
          </Button>
        </div>
      )}
    </div>
  )
}
