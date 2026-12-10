import { o } from "../../types";

const STOP = [
  o("-s --signal", "Signal to send to the container", "value"),
  o("-t --timeout", "Seconds to wait before killing the container", "value"),
];

export default STOP;
