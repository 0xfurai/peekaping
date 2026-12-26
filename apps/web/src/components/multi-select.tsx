import * as React from "react";
import { cva, type VariantProps } from "class-variance-authority";
import {
  CheckIcon,
  XCircle,
  ChevronDown,
  XIcon,
  WandSparkles,
} from "lucide-react";

import { cn } from "@/lib/utils";
import { Separator } from "@/components/ui/separator";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import { Input } from "./ui/input";
import { useLocalizedTranslation } from "@/hooks/useTranslation";

/**
 * Variants for the multi-select component to handle different styles.
 * Uses class-variance-authority (cva) to define different styles based on "variant" prop.
 */
const multiSelectVariants = cva(
  "m-1 transition ease-in-out delay-150 hover:-translate-y-1 hover:scale-110 duration-300",
  {
    variants: {
      variant: {
        default:
          "border-foreground/10 text-foreground bg-card hover:bg-card/80",
        secondary:
          "border-foreground/10 bg-secondary text-secondary-foreground hover:bg-secondary/80",
        destructive:
          "border-transparent bg-destructive text-destructive-foreground hover:bg-destructive/80",
        inverted: "inverted",
      },
    },
    defaultVariants: {
      variant: "default",
    },
  }
);

/**
 * Props for MultiSelect component
 */
interface MultiSelectProps
  extends React.ButtonHTMLAttributes<HTMLButtonElement>,
    VariantProps<typeof multiSelectVariants> {
  /**
   * An array of option objects to be displayed in the multi-select component.
   * Each option object has a label, value, and an optional icon.
   */
  options: {
    /** The text to display for the option. */
    label: string;
    /** The unique value associated with the option. */
    value: string;
    /** Optional icon component to display alongside the option. */
    icon?: React.ComponentType<{ className?: string }>;
    /** A disabled option can't be selected. A selected one can still be unselected. */
    disabled?: boolean;
  }[];

  /**
   * Callback function triggered when the selected values change.
   * Receives an array of the new selected values.
   */
  onValueChange: (value: string[]) => void;

  /** The default selected values when the component mounts. */
  // defaultValue?: string[];

  /** The selected values. */
  value: string[];

  /**
   * Placeholder text to be displayed when no values are selected.
   * Optional, defaults to "Select options".
   */
  placeholder?: string;

  /**
   * Animation duration in seconds for the visual effects (e.g., bouncing badges).
   * Optional, defaults to 0 (no animation).
   */
  animation?: number;

  /**
   * Maximum number of items to display. Extra selected items will be summarized.
   * Optional, defaults to 3.
   */
  maxCount?: number;

  /**
   * The modality of the popover. When set to true, interaction with outside elements
   * will be disabled and only popover content will be visible to screen readers.
   * Optional, defaults to false.
   */
  modalPopover?: boolean;

  /**
   * If true, renders the multi-select component as a child of another component.
   * Optional, defaults to false.
   */
  asChild?: boolean;

  /**
   * Additional class names to apply custom styles to the multi-select component.
   * Optional, can be used to add custom styles.
   */
  className?: string;

  /**
   * Current search query value
   */
  search?: string;

  /**
   * Callback when search value changes
   */
  onSearchChange?: (value: string) => void;
}

// Add type for selected item with label
type SelectedItem = {
  label: string;
  value: string;
  icon?: React.ComponentType<{ className?: string }>;
};

export const MultiSelect = React.forwardRef<
  HTMLButtonElement,
  MultiSelectProps
>(
  (
    {
      options,
      onValueChange,
      variant,
      placeholder = "Select options",
      animation = 0,
      maxCount = 3,
      modalPopover = false,
      className,
      value: selectedValues,
      search = "",
      onSearchChange,
      ...props
    },
    ref
  ) => {
    const { t } = useLocalizedTranslation();
    const [isPopoverOpen, setIsPopoverOpen] = React.useState(false);
    const [isAnimating, setIsAnimating] = React.useState(false);
    // Add state to store selected items with their labels
    const [selectedItems, setSelectedItems] = React.useState<SelectedItem[]>(
      []
    );

    // Update selectedItems when selectedValues or options change
    React.useEffect(() => {
      const newSelectedItems = selectedValues.map((value) => {
        // Try to find in current options first
        const option = options.find((o) => o.value === value);
        if (option) {
          return option;
        }
        // If not found in options, try to find in existing selectedItems
        const existingItem = selectedItems.find((item) => item.value === value);
        if (existingItem) {
          return existingItem;
        }
        // If not found anywhere, use value as label
        return { label: value, value };
      });
      setSelectedItems(newSelectedItems);
    }, [selectedValues, options]);

    // Filter options based on search while keeping selected items visible
    const filteredOptions = React.useMemo(() => {
      // Spaces around the search, as in a pasted value, don't hide the options it matches
      const searchLower = search.trim().toLowerCase();
      if (!searchLower) return options;

      return options.filter(
        (option) =>
          option.label.toLowerCase().includes(searchLower) ||
          selectedValues.includes(option.value)
      );
    }, [options, search, selectedValues]);

    // The option the keyboard points at, by value, so that it survives a change of the list. It is
    // only active while the list shows it.
    const [activeValue, setActiveValue] = React.useState<string | null>(null);
    const listId = React.useId();
    const activeIndex = filteredOptions.findIndex(
      (option) => option.value === activeValue
    );
    const optionId = (index: number) => `${listId}-option-${index}`;
    // A disabled option that isn't selected can't be chosen, so the arrow keys pass over it
    const canToggle = (option: (typeof options)[number]) =>
      !option.disabled || selectedValues.includes(option.value);

    React.useEffect(() => {
      if (!isPopoverOpen) setActiveValue(null);
    }, [isPopoverOpen]);

    React.useEffect(() => {
      if (activeIndex < 0) return;
      document
        .getElementById(optionId(activeIndex))
        ?.scrollIntoView?.({ block: "nearest" });
      // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [activeIndex]);

    const moveActive = (step: 1 | -1) => {
      const count = filteredOptions.length;
      for (let i = 1; i <= count; i++) {
        // From no active option, ArrowDown starts at the first and ArrowUp at the last
        const from = activeIndex < 0 ? (step === 1 ? -1 : count) : activeIndex;
        const index = (((from + step * i) % count) + count) % count;
        if (canToggle(filteredOptions[index])) {
          setActiveValue(filteredOptions[index].value);
          return;
        }
      }
    };

    const handleInputKeyDown = (
      event: React.KeyboardEvent<HTMLInputElement>
    ) => {
      if (event.key === "ArrowDown" || event.key === "ArrowUp") {
        event.preventDefault();
        moveActive(event.key === "ArrowDown" ? 1 : -1);
      } else if (
        activeIndex >= 0 &&
        (event.key === "Enter" ||
          // A space is a character of the search, so it only picks while the search is empty
          (event.key === " " && !event.currentTarget.value))
      ) {
        event.preventDefault();
        toggleOption(filteredOptions[activeIndex].value);
      } else if (event.key === "Enter") {
        setIsPopoverOpen(true);
      } else if (event.key === "Backspace" && !event.currentTarget.value) {
        const newSelectedValues = [...selectedValues];
        newSelectedValues.pop();
        // setSelectedValues(newSelectedValues);
        onValueChange(newSelectedValues);
      }
    };

    const toggleOption = (option: string) => {
      const disabled = options.find((o) => o.value === option)?.disabled;
      if (disabled && !selectedValues.includes(option)) return;
      const newSelectedValues = selectedValues.includes(option)
        ? selectedValues.filter((value) => value !== option)
        : [...selectedValues, option];
      onValueChange(newSelectedValues);
    };

    const handleClear = () => {
      onValueChange([]);
    };

    const handleTogglePopover = () => {
      setIsPopoverOpen((prev) => !prev);
    };

    const clearExtraOptions = () => {
      const newSelectedValues = selectedValues.slice(0, maxCount);
      onValueChange(newSelectedValues);
    };

    return (
      <Popover
        open={isPopoverOpen}
        onOpenChange={setIsPopoverOpen}
        modal={modalPopover}
      >
        <PopoverTrigger asChild>
          <Button
            ref={ref}
            {...props}
            onClick={handleTogglePopover}
            className={cn(
              "flex w-full p-1 rounded-md border min-h-10 h-auto items-center justify-between bg-card bg-none shadow-xs hover:bg-card hover:brightness-100 dark:bg-input/30 dark:hover:bg-input/50 [&_svg]:pointer-events-auto",
              className
            )}
          >
            {selectedValues.length > 0 ? (
              <div className="flex justify-between items-center w-full">
                <div className="flex flex-wrap items-center">
                  {selectedValues.slice(0, maxCount).map((value) => {
                    // Use selectedItems instead of searching in options
                    const selectedItem = selectedItems.find(
                      (item) => item.value === value
                    );
                    const IconComponent = selectedItem?.icon;

                    return (
                      <Badge
                        key={value}
                        className={cn(
                          isAnimating ? "animate-bounce" : "",
                          multiSelectVariants({ variant })
                        )}
                        style={{ animationDuration: `${animation}s` }}
                      >
                        {IconComponent && (
                          <IconComponent className="h-4 w-4 mr-2" />
                        )}
                        {selectedItem?.label || value}
                        <XCircle
                          className="ml-2 h-4 w-4 cursor-pointer"
                          onClick={(event) => {
                            event.stopPropagation();
                            toggleOption(value);
                          }}
                        />
                      </Badge>
                    );
                  })}
                  {selectedValues.length > maxCount && (
                    <Badge
                      className={cn(
                        "bg-transparent text-foreground border-foreground/1 hover:bg-transparent",
                        isAnimating ? "animate-bounce" : "",
                        multiSelectVariants({ variant })
                      )}
                      style={{ animationDuration: `${animation}s` }}
                    >
                      {`+ ${selectedValues.length - maxCount} more`}
                      <XCircle
                        className="ml-2 h-4 w-4 cursor-pointer"
                        onClick={(event) => {
                          event.stopPropagation();
                          clearExtraOptions();
                        }}
                      />
                    </Badge>
                  )}
                </div>
                <div
                  className="flex items-center justify-between"
                  onClick={(event) => {
                    event.stopPropagation();
                    handleClear();
                  }}
                >
                  <XIcon className="h-4 mx-2 cursor-pointer text-muted-foreground" />
                  <Separator
                    orientation="vertical"
                    className="flex min-h-6 h-full"
                  />
                  <ChevronDown className="h-4 mx-2 cursor-pointer text-muted-foreground" />
                </div>
              </div>
            ) : (
              <div className="flex items-center justify-between w-full mx-auto">
                <span className="text-sm text-muted-foreground mx-3">
                  {placeholder}
                </span>
                <ChevronDown className="h-4 cursor-pointer text-muted-foreground mx-2" />
              </div>
            )}
          </Button>
        </PopoverTrigger>

        <PopoverContent
          className="w-auto p-0"
          align="start"
          onEscapeKeyDown={() => setIsPopoverOpen(false)}
        >
          <Input
            placeholder="Search..."
            role="combobox"
            aria-expanded
            aria-controls={listId}
            aria-activedescendant={
              activeIndex >= 0 ? optionId(activeIndex) : undefined
            }
            onKeyDown={handleInputKeyDown}
            value={search}
            onChange={(e) => onSearchChange?.(e.target.value)}
            className="border-none rounded-none border-b focus-visible:ring-0"
          />

          <div
            id={listId}
            role="listbox"
            aria-multiselectable
            className="max-h-[300px] overflow-y-auto"
          >
            {filteredOptions.map((option, index) => {
              const isSelected = selectedValues.includes(option.value);
              return (
                <div
                  key={option.value}
                  id={optionId(index)}
                  role="option"
                  aria-selected={isSelected}
                  aria-disabled={option.disabled && !isSelected ? true : undefined}
                  onClick={() => toggleOption(option.value)}
                  className={cn(
                    "cursor-pointer flex items-center gap-2 px-3 py-2.5 text-sm text-foreground/90 hover:bg-muted/80 hover:text-foreground transition-colors duration-150 ease-in-out rounded-sm",
                    isSelected && "bg-muted/50",
                    index === activeIndex && "bg-muted text-foreground",
                    option.disabled && !isSelected && "cursor-not-allowed opacity-50 hover:bg-transparent"
                  )}
                >
                  <div
                    className={cn(
                      "mr-2 flex h-4 w-4 items-center justify-center rounded-sm border border-primary",
                      isSelected
                        ? "bg-primary text-primary-foreground"
                        : "opacity-50 [&_svg]:invisible"
                    )}
                  >
                    <CheckIcon className="h-4 w-4" />
                  </div>
                  {option.icon && (
                    <option.icon className="mr-2 h-4 w-4 text-muted-foreground" />
                  )}
                  <span>{option.label}</span>
                </div>
              );
            })}
            {filteredOptions.length === 0 && (
              <div className="p-2 text-sm text-muted-foreground text-center">
                {t("common.no_options_found")}
              </div>
            )}
          </div>
        </PopoverContent>

        {animation > 0 && selectedValues.length > 0 && (
          <WandSparkles
            className={cn(
              "cursor-pointer my-2 text-foreground bg-background w-3 h-3",
              isAnimating ? "" : "text-muted-foreground"
            )}
            onClick={() => setIsAnimating(!isAnimating)}
          />
        )}
      </Popover>
    );
  }
);

MultiSelect.displayName = "MultiSelect";
