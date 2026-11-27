import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui"
import type { Visibility } from "@/lib/types"

const items: { label: string; value: Visibility }[] = [
  { label: "Public", value: "public" },
  { label: "Private", value: "private" },
]

export function VisibilitySelect({
  id,
  value,
  onChange,
}: {
  id: string
  value: Visibility
  onChange: (visibility: Visibility) => void
}) {
  return (
    <Select items={items} value={value} onValueChange={(v) => v && onChange(v)}>
      <SelectTrigger id={id} className="w-full">
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        {items.map((item) => (
          <SelectItem key={item.value} value={item.value}>
            {item.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  )
}
