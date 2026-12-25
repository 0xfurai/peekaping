import {
  KeyboardSensor,
  MouseSensor,
  TouchSensor,
  useSensor,
  useSensors,
  type KeyboardCoordinateGetter,
} from "@dnd-kit/core";

// What starts a drag: mouse, touch or keyboard
export const useDragSensors = (coordinateGetter: KeyboardCoordinateGetter) =>
  useSensors(
    // A few pixels and a short press first, so that a click and a scroll stay what they are
    useSensor(MouseSensor, { activationConstraint: { distance: 4 } }),
    useSensor(TouchSensor, { activationConstraint: { delay: 150, tolerance: 8 } }),
    useSensor(KeyboardSensor, { coordinateGetter })
  );
