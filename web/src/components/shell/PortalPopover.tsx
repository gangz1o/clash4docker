import { Popover, type PopoverProps } from '@/components/ui/Popover';

export type PortalPopoverProps = PopoverProps;

export function PortalPopover(props: PortalPopoverProps) {
  return <Popover {...props} />;
}
