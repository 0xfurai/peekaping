import { Button } from "@/components/ui/button";
import { Link } from "react-router-dom";

const EmptyList = ({
  title,
  text,
  actionText,
  onClick,
  secondaryActionText,
  secondaryTo,
}: {
  title: string;
  text: string;
  actionText: string;
  onClick: () => void;
  // A second action, shown beside the first, which stays the primary one: a link to another page
  secondaryActionText?: string;
  secondaryTo?: string;
}) => {
  const primary = (
    <Button onClick={onClick}>{actionText}</Button>
  );
  const secondary =
    secondaryActionText && secondaryTo ? (
      <Button variant="outline" asChild>
        <Link to={secondaryTo}>{secondaryActionText}</Link>
      </Button>
    ) : null;

  return (
    <div className="flex flex-col items-center justify-center rounded-2xl border bg-card px-6 py-16 text-center shadow-panel">
      <h3 className="text-lg font-semibold mb-2">{title}</h3>
      <p className="text-muted-foreground mb-6 max-w-sm">{text}</p>
      {secondary ? (
        <div className="flex flex-wrap items-center justify-center gap-2">
          {primary}
          {secondary}
        </div>
      ) : (
        primary
      )}
    </div>
  );
};

export default EmptyList;
