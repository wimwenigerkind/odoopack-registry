import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar"

export function UserAvatar({
  hash,
  name,
  pixels = 32,
  className,
}: {
  hash: string | undefined | null
  name: string
  pixels?: number
  className?: string
}) {
  return (
    <Avatar className={className}>
      {hash && (
        <AvatarImage
          src={`https://www.gravatar.com/avatar/${hash}?s=${pixels * 2}&d=identicon`}
          // The name always stands next to the avatar or labels its button.
          alt=""
        />
      )}
      <AvatarFallback aria-hidden>{name.slice(0, 1).toUpperCase()}</AvatarFallback>
    </Avatar>
  )
}
